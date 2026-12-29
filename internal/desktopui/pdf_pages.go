package desktopui

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"

	"github.com/AlexGalhardo/transylo/internal/pdf"
)

// Bounded read caps so CountPDFPages never buffers giant PDFs into RAM.
const (
	pdfTailWindow     = 64 << 10
	pdfInitXrefChunk  = 64 << 10
	pdfMaxXrefBytes   = 2 << 20
	pdfMaxStreamBytes = 4 << 20
	pdfMaxObjectBytes = 64 << 10
	pdfMaxRevisions   = 64
	pdfMaxXrefEntries = 200_000
	pdfMaxDictDepth   = 32
	pdfMaxObjStmCache = 8
)

// CountPDFPages returns the exact page count of the PDF at path using a
// pure-Go, bounded-memory parser (no full-file read). It reads the latest
// cross-reference table or cross-reference stream (following /Prev incremental
// updates and /XRefStm hybrid sections), resolves /Root -> /Pages -> /Count,
// returns pdf.ErrEncrypted for encrypted documents, and returns an error for
// corrupt or truncated documents rather than guessing.
func CountPDFPages(path string) (int, error) {
	if err := pdf.ValidateHeader(path); err != nil {
		return 0, err
	}

	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("desktopui: open pdf: %w", err)
	}
	defer func() { _ = f.Close() }()

	stat, err := f.Stat()
	if err != nil {
		return 0, fmt.Errorf("desktopui: stat pdf: %w", err)
	}
	if stat.IsDir() || stat.Size() == 0 {
		return 0, errors.New("desktopui: pdf file is empty")
	}

	r := &pdfReader{
		f:           f,
		size:        stat.Size(),
		xref:        make(map[int]xrefEntry),
		objStmCache: make(map[int]*parsedObjStm),
	}

	return r.pageCount()
}

type xrefKind uint8

const (
	xrefFree xrefKind = iota
	xrefUncompressed
	xrefCompressed
)

type xrefEntry struct {
	kind   xrefKind
	offset int64 // byte offset for xrefUncompressed
	objStm int   // object stream number for xrefCompressed
	index  int   // index inside object stream for xrefCompressed
}

type parsedObjStm struct {
	data    []byte
	first   int
	entries []objStmEntry
}

type objStmEntry struct {
	objNum int
	relOff int
}

type pdfReader struct {
	f           *os.File
	size        int64
	xref        map[int]xrefEntry
	rootObj     int
	objStmCache map[int]*parsedObjStm
}

func (r *pdfReader) pageCount() (int, error) {
	startOffset, err := r.findStartXRef()
	if err != nil {
		return 0, err
	}

	visited := make(map[int64]bool)
	offset := startOffset
	for range pdfMaxRevisions {
		if offset <= 0 || offset >= r.size {
			return 0, fmt.Errorf("desktopui: invalid xref offset %d", offset)
		}
		if visited[offset] {
			return 0, errors.New("desktopui: cyclic /Prev xref chain")
		}
		visited[offset] = true

		prev, err := r.parseXRefAt(offset, visited)
		if err != nil {
			return 0, err
		}
		if prev == 0 {
			break
		}
		offset = prev
	}

	if r.rootObj <= 0 {
		return 0, errors.New("desktopui: pdf trailer has no /Root reference")
	}

	rootVal, err := r.readObject(r.rootObj, 0)
	if err != nil {
		return 0, fmt.Errorf("desktopui: read /Root object %d: %w", r.rootObj, err)
	}
	rootDict, ok := rootVal.(pdfDict)
	if !ok {
		return 0, errors.New("desktopui: /Root object is not a dictionary")
	}
	if typ, ok := rootDict["Type"].(pdfName); ok && typ != "Catalog" {
		return 0, fmt.Errorf("desktopui: /Root has unexpected /Type /%s", typ)
	}

	pagesRef, ok := rootDict["Pages"].(pdfRef)
	if !ok || pagesRef.obj <= 0 {
		return 0, errors.New("desktopui: /Root catalog has no /Pages reference")
	}

	pagesVal, err := r.readObject(pagesRef.obj, 0)
	if err != nil {
		return 0, fmt.Errorf("desktopui: read /Pages object %d: %w", pagesRef.obj, err)
	}
	pagesDict, ok := pagesVal.(pdfDict)
	if !ok {
		return 0, errors.New("desktopui: /Pages object is not a dictionary")
	}
	if typ, ok := pagesDict["Type"].(pdfName); ok && typ != "Pages" {
		return 0, fmt.Errorf("desktopui: /Pages object has unexpected /Type /%s", typ)
	}

	countVal, exists := pagesDict["Count"]
	if !exists {
		return 0, errors.New("desktopui: /Pages dictionary has no /Count entry")
	}
	if ref, isRef := countVal.(pdfRef); isRef {
		countVal, err = r.readObject(ref.obj, 0)
		if err != nil {
			return 0, fmt.Errorf("desktopui: resolve indirect /Count %d: %w", ref.obj, err)
		}
	}

	countInt, ok := countVal.(int64)
	if !ok || countInt < 1 {
		return 0, fmt.Errorf("desktopui: invalid /Pages /Count value %v", countVal)
	}
	if countInt > pdf.MaxPages {
		return 0, &pdf.TooManyPagesError{Pages: int(countInt), Limit: pdf.MaxPages}
	}

	return int(countInt), nil
}

func (r *pdfReader) readWindow(offset int64, maxLen int) ([]byte, error) {
	if offset < 0 || offset >= r.size {
		return nil, fmt.Errorf("desktopui: offset %d out of range [0,%d)", offset, r.size)
	}
	n := min(r.size-offset, int64(maxLen))
	buf := make([]byte, n)
	readN, err := r.f.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:readN], nil
}

func (r *pdfReader) findStartXRef() (int64, error) {
	start := max(r.size-pdfTailWindow, 0)
	tail, err := r.readWindow(start, pdfTailWindow)
	if err != nil {
		return 0, err
	}

	needle := []byte("startxref")
	pos := len(tail)
	for {
		idx := bytes.LastIndex(tail[:pos], needle)
		if idx < 0 {
			return 0, errors.New("desktopui: pdf has no startxref marker")
		}
		beforeOK := idx == 0 || isPDFSpace(tail[idx-1]) || isPDFDelim(tail[idx-1])
		afterPos := idx + len(needle)
		afterOK := afterPos < len(tail) && isPDFSpace(tail[afterPos])
		if beforeOK && afterOK {
			lex := &pdfLexer{b: tail[afterPos:]}
			off, ok := lex.readInt()
			if ok && off > 0 && off < r.size {
				return off, nil
			}
		}
		pos = idx
	}
}

func (r *pdfReader) parseXRefAt(offset int64, visited map[int64]bool) (int64, error) {
	head, err := r.readWindow(offset, 64)
	if err != nil {
		return 0, err
	}
	lex := &pdfLexer{b: head}
	lex.skipWS()
	if bytes.HasPrefix(lex.b[lex.pos:], []byte("xref")) {
		after := lex.pos + 4
		if after < len(lex.b) && isPDFSpace(lex.b[after]) {
			return r.parseClassicXRef(offset, visited)
		}
	}

	return r.parseXRefStream(offset)
}

func (r *pdfReader) parseClassicXRef(offset int64, visited map[int64]bool) (int64, error) {
	// Grow bounded window until we capture the full xref table + trailer dictionary.
	for chunkSize := pdfInitXrefChunk; chunkSize <= pdfMaxXrefBytes; chunkSize *= 2 {
		buf, err := r.readWindow(offset, chunkSize)
		if err != nil {
			return 0, err
		}

		prev, complete, err := r.tryParseClassicXRef(buf, visited)
		if err != nil {
			return 0, err
		}
		if complete {
			return prev, nil
		}
		if offset+int64(len(buf)) >= r.size {
			break
		}
	}

	return 0, errors.New("desktopui: truncated or oversized classic xref table")
}

func (r *pdfReader) tryParseClassicXRef(buf []byte, visited map[int64]bool) (prev int64, complete bool, err error) {
	lex := &pdfLexer{b: buf}
	kw, ok := lex.readKeyword()
	if !ok || kw != "xref" {
		return 0, false, errors.New("desktopui: expected xref keyword")
	}

	type pendingEntry struct {
		obj   int
		entry xrefEntry
	}
	var entries []pendingEntry

	for {
		lex.skipWS()
		if lex.pos >= len(lex.b) {
			return 0, false, nil // need larger window
		}
		if bytes.HasPrefix(lex.b[lex.pos:], []byte("trailer")) {
			after := lex.pos + len("trailer")
			if after >= len(lex.b) || isPDFSpace(lex.b[after]) || lex.b[after] == '<' {
				lex.pos = after
				break
			}
		}

		firstObj, ok1 := lex.readInt()
		count, ok2 := lex.readInt()
		if !ok1 || !ok2 || firstObj < 0 || count < 0 || count > pdfMaxXrefEntries {
			return 0, false, errors.New("desktopui: malformed xref subsection header")
		}

		for i := range int(count) {
			off, okO := lex.readInt()
			_, okG := lex.readInt()
			flag, okF := lex.readKeyword()
			if !okO || !okG || !okF {
				if lex.pos >= len(lex.b)-32 {
					return 0, false, nil // need larger window
				}
				return 0, false, errors.New("desktopui: malformed xref table entry")
			}

			objNum := int(firstObj) + i
			switch flag {
			case "n":
				entries = append(entries, pendingEntry{
					obj:   objNum,
					entry: xrefEntry{kind: xrefUncompressed, offset: off},
				})
			case "f":
				entries = append(entries, pendingEntry{
					obj:   objNum,
					entry: xrefEntry{kind: xrefFree},
				})
			default:
				return 0, false, fmt.Errorf("desktopui: invalid xref flag %q", flag)
			}
		}
	}

	val, ok := lex.readValue(0)
	if !ok {
		return 0, false, nil // trailer dictionary may be cut off at window edge
	}
	trailer, ok := val.(pdfDict)
	if !ok {
		return 0, false, errors.New("desktopui: trailer is not a dictionary")
	}

	if err := checkNotEncrypted(trailer); err != nil {
		return 0, false, err
	}

	for _, pe := range entries {
		if _, exists := r.xref[pe.obj]; !exists {
			if len(r.xref) >= pdfMaxXrefEntries {
				return 0, false, errors.New("desktopui: pdf exceeds maximum xref entries")
			}
			r.xref[pe.obj] = pe.entry
		}
	}

	if r.rootObj == 0 {
		if rootRef, ok := trailer["Root"].(pdfRef); ok && rootRef.obj > 0 {
			r.rootObj = rootRef.obj
		}
	}

	// Hybrid-reference PDFs store compressed objects in an auxiliary /XRefStm.
	if stmOff, ok := trailer["XRefStm"].(int64); ok && stmOff > 0 && stmOff < r.size && !visited[stmOff] {
		visited[stmOff] = true
		if _, err := r.parseXRefStream(stmOff); err != nil {
			return 0, false, err
		}
	}

	if p, ok := trailer["Prev"].(int64); ok && p > 0 {
		return p, true, nil
	}

	return 0, true, nil
}

func (r *pdfReader) parseXRefStream(offset int64) (int64, error) {
	head, err := r.readWindow(offset, pdfMaxObjectBytes)
	if err != nil {
		return 0, err
	}
	lex := &pdfLexer{b: head}
	if _, ok := lex.readInt(); !ok {
		return 0, errors.New("desktopui: expected xref stream object number")
	}
	if _, ok := lex.readInt(); !ok {
		return 0, errors.New("desktopui: expected xref stream generation")
	}
	kw, ok := lex.readKeyword()
	if !ok || kw != "obj" {
		return 0, errors.New("desktopui: expected obj keyword for xref stream")
	}

	val, ok := lex.readValue(0)
	if !ok {
		return 0, errors.New("desktopui: malformed xref stream dictionary")
	}
	dict, ok := val.(pdfDict)
	if !ok {
		return 0, errors.New("desktopui: xref stream value is not a dictionary")
	}
	if typ, ok := dict["Type"].(pdfName); !ok || typ != "XRef" {
		return 0, errors.New("desktopui: stream object is not /Type /XRef")
	}
	if err := checkNotEncrypted(dict); err != nil {
		return 0, err
	}

	if r.rootObj == 0 {
		if rootRef, ok := dict["Root"].(pdfRef); ok && rootRef.obj > 0 {
			r.rootObj = rootRef.obj
		}
	}

	streamData, err := r.readDecodedStream(offset, head, lex.pos, dict)
	if err != nil {
		return 0, fmt.Errorf("desktopui: decode xref stream: %w", err)
	}

	wArr, ok := dict["W"].(pdfArray)
	if !ok || len(wArr) != 3 {
		return 0, errors.New("desktopui: xref stream missing valid /W array")
	}
	var w [3]int
	stride := 0
	for i := range 3 {
		n, ok := wArr[i].(int64)
		if !ok || n < 0 || n > 8 {
			return 0, errors.New("desktopui: invalid /W width in xref stream")
		}
		w[i] = int(n)
		stride += int(n)
	}
	if stride == 0 {
		return 0, errors.New("desktopui: zero-width /W in xref stream")
	}

	sizeVal, ok := dict["Size"].(int64)
	if !ok || sizeVal <= 0 {
		return 0, errors.New("desktopui: xref stream missing valid /Size")
	}

	var indexPairs [][2]int
	if idxArr, hasIdx := dict["Index"].(pdfArray); hasIdx {
		if len(idxArr) == 0 || len(idxArr)%2 != 0 {
			return 0, errors.New("desktopui: invalid /Index array in xref stream")
		}
		for i := 0; i < len(idxArr); i += 2 {
			first, ok1 := idxArr[i].(int64)
			cnt, ok2 := idxArr[i+1].(int64)
			if !ok1 || !ok2 || first < 0 || cnt < 0 {
				return 0, errors.New("desktopui: invalid /Index pair in xref stream")
			}
			indexPairs = append(indexPairs, [2]int{int(first), int(cnt)})
		}
	} else {
		indexPairs = [][2]int{{0, int(sizeVal)}}
	}

	pos := 0
	for _, pair := range indexPairs {
		firstObj, count := pair[0], pair[1]
		for i := range count {
			if pos+stride > len(streamData) {
				return 0, errors.New("desktopui: truncated xref stream data")
			}
			f1 := uint64(1)
			if w[0] > 0 {
				f1 = readBigEndianUint(streamData[pos : pos+w[0]])
			}
			f2 := readBigEndianUint(streamData[pos+w[0] : pos+w[0]+w[1]])
			f3 := readBigEndianUint(streamData[pos+w[0]+w[1] : pos+stride])
			pos += stride

			objNum := firstObj + i
			if _, exists := r.xref[objNum]; exists {
				continue
			}
			if len(r.xref) >= pdfMaxXrefEntries {
				return 0, errors.New("desktopui: pdf exceeds maximum xref entries")
			}
			switch f1 {
			case 0:
				r.xref[objNum] = xrefEntry{kind: xrefFree}
			case 1:
				if f2 > math.MaxInt64 {
					return 0, errors.New("desktopui: xref stream offset out of range")
				}

				r.xref[objNum] = xrefEntry{kind: xrefUncompressed, offset: int64(f2)}
			case 2:
				if f2 > math.MaxInt32 || f3 > math.MaxInt32 {
					return 0, errors.New("desktopui: xref stream object number out of range")
				}

				r.xref[objNum] = xrefEntry{kind: xrefCompressed, objStm: int(f2), index: int(f3)}
			}
		}
	}

	if prev, ok := dict["Prev"].(int64); ok && prev > 0 {
		return prev, nil
	}

	return 0, nil
}

func (r *pdfReader) readObject(objNum, depth int) (pdfVal, error) {
	if depth > 8 {
		return nil, errors.New("desktopui: object dereference depth exceeded")
	}
	entry, ok := r.xref[objNum]
	if !ok || entry.kind == xrefFree {
		return nil, fmt.Errorf("desktopui: object %d not in xref", objNum)
	}

	if entry.kind == xrefCompressed {
		return r.readCompressedObject(objNum, entry.objStm, entry.index, depth+1)
	}

	buf, err := r.readWindow(entry.offset, pdfMaxObjectBytes)
	if err != nil {
		return nil, err
	}
	lex := &pdfLexer{b: buf}
	n, ok1 := lex.readInt()
	_, ok2 := lex.readInt()
	kw, ok3 := lex.readKeyword()
	if !ok1 || !ok2 || !ok3 || kw != "obj" || int(n) != objNum {
		return nil, fmt.Errorf("desktopui: object header mismatch for %d at offset %d", objNum, entry.offset)
	}
	val, ok := lex.readValue(0)
	if !ok {
		return nil, fmt.Errorf("desktopui: malformed value for object %d", objNum)
	}
	return val, nil
}

func (r *pdfReader) readCompressedObject(objNum, objStmNum, index, _ int) (pdfVal, error) {
	stm, cached := r.objStmCache[objStmNum]
	if !cached {
		entry, ok := r.xref[objStmNum]
		if !ok || entry.kind != xrefUncompressed {
			return nil, fmt.Errorf("desktopui: object stream %d not found", objStmNum)
		}
		head, err := r.readWindow(entry.offset, pdfMaxObjectBytes)
		if err != nil {
			return nil, err
		}
		lex := &pdfLexer{b: head}
		n, ok1 := lex.readInt()
		_, ok2 := lex.readInt()
		kw, ok3 := lex.readKeyword()
		if !ok1 || !ok2 || !ok3 || kw != "obj" || int(n) != objStmNum {
			return nil, fmt.Errorf("desktopui: object stream %d header mismatch", objStmNum)
		}
		val, ok := lex.readValue(0)
		if !ok {
			return nil, fmt.Errorf("desktopui: object stream %d malformed dict", objStmNum)
		}
		dict, ok := val.(pdfDict)
		if !ok {
			return nil, fmt.Errorf("desktopui: object stream %d value is not dict", objStmNum)
		}
		if typ, ok := dict["Type"].(pdfName); !ok || typ != "ObjStm" {
			return nil, fmt.Errorf("desktopui: object %d is not /Type /ObjStm", objStmNum)
		}

		nVal, okN := dict["N"].(int64)
		firstVal, okFirst := dict["First"].(int64)
		if !okN || !okFirst || nVal <= 0 || firstVal < 0 {
			return nil, fmt.Errorf("desktopui: object stream %d missing /N or /First", objStmNum)
		}

		decoded, err := r.readDecodedStream(entry.offset, head, lex.pos, dict)
		if err != nil {
			return nil, fmt.Errorf("desktopui: decode object stream %d: %w", objStmNum, err)
		}
		if int(firstVal) > len(decoded) {
			return nil, fmt.Errorf("desktopui: object stream %d /First past end", objStmNum)
		}

		headerLex := &pdfLexer{b: decoded[:firstVal]}
		entries := make([]objStmEntry, 0, nVal)
		for range int(nVal) {
			oNum, ok1 := headerLex.readInt()
			rel, ok2 := headerLex.readInt()
			if !ok1 || !ok2 || rel < 0 {
				return nil, fmt.Errorf("desktopui: object stream %d malformed index table", objStmNum)
			}
			entries = append(entries, objStmEntry{objNum: int(oNum), relOff: int(rel)})
		}

		stm = &parsedObjStm{data: decoded, first: int(firstVal), entries: entries}
		if len(r.objStmCache) < pdfMaxObjStmCache {
			r.objStmCache[objStmNum] = stm
		}
	}

	if index < 0 || index >= len(stm.entries) {
		return nil, fmt.Errorf("desktopui: object stream %d index %d out of range", objStmNum, index)
	}
	if stm.entries[index].objNum != objNum {
		// Fall back to scanning entries by object number if index disagrees.
		found := -1
		for i, e := range stm.entries {
			if e.objNum == objNum {
				found = i
				break
			}
		}
		if found < 0 {
			return nil, fmt.Errorf("desktopui: object %d not in object stream %d", objNum, objStmNum)
		}
		index = found
	}

	start := stm.first + stm.entries[index].relOff
	end := len(stm.data)
	if index+1 < len(stm.entries) {
		if nextStart := stm.first + stm.entries[index+1].relOff; nextStart >= start && nextStart <= len(stm.data) {
			end = nextStart
		}
	}
	if start < stm.first || start >= end {
		return nil, fmt.Errorf("desktopui: object %d slice invalid in object stream %d", objNum, objStmNum)
	}

	lex := &pdfLexer{b: stm.data[start:end]}
	val, ok := lex.readValue(0)
	if !ok {
		return nil, fmt.Errorf("desktopui: malformed compressed object %d", objNum)
	}
	return val, nil
}

func (r *pdfReader) readDecodedStream(objOffset int64, head []byte, afterDict int, dict pdfDict) ([]byte, error) {
	lex := &pdfLexer{b: head, pos: afterDict}
	kw, ok := lex.readKeyword()
	if !ok || kw != "stream" {
		return nil, errors.New("expected stream keyword")
	}
	dataRel := lex.pos
	if dataRel < len(head) && head[dataRel] == '\r' {
		dataRel++
	}
	if dataRel < len(head) && head[dataRel] == '\n' {
		dataRel++
	}

	lengthVal, exists := dict["Length"]
	if !exists {
		return nil, errors.New("stream missing /Length")
	}
	if ref, isRef := lengthVal.(pdfRef); isRef {
		var err error
		lengthVal, err = r.readObject(ref.obj, 1)
		if err != nil {
			return nil, fmt.Errorf("resolve stream /Length: %w", err)
		}
	}
	streamLen, ok := lengthVal.(int64)
	if !ok || streamLen < 0 || streamLen > pdfMaxStreamBytes {
		return nil, fmt.Errorf("invalid or oversized stream /Length %v", lengthVal)
	}

	streamStart := objOffset + int64(dataRel)
	if streamStart+streamLen > r.size {
		return nil, errors.New("stream extends past end of file")
	}

	raw := make([]byte, streamLen)
	if _, err := r.f.ReadAt(raw, streamStart); err != nil {
		return nil, err
	}

	filters, err := extractFilters(dict["Filter"])
	if err != nil {
		return nil, err
	}

	decoded := raw
	for _, flt := range filters {
		switch flt {
		case "FlateDecode":
			zr, err := zlib.NewReader(bytes.NewReader(decoded))
			if err != nil {
				return nil, fmt.Errorf("zlib open: %w", err)
			}
			out, err := io.ReadAll(io.LimitReader(zr, pdfMaxStreamBytes+1))
			closeErr := zr.Close()
			if err != nil {
				return nil, fmt.Errorf("zlib read: %w", err)
			}
			if closeErr != nil {
				return nil, fmt.Errorf("zlib close: %w", closeErr)
			}
			if len(out) > pdfMaxStreamBytes {
				return nil, errors.New("decompressed stream exceeds size limit")
			}
			decoded = out
		default:
			return nil, fmt.Errorf("unsupported stream filter /%s", flt)
		}
	}

	if parms, ok := dict["DecodeParms"].(pdfDict); ok {
		decoded, err = applyDecodeParms(decoded, parms)
		if err != nil {
			return nil, err
		}
	} else if parmsArr, ok := dict["DecodeParms"].(pdfArray); ok && len(parmsArr) > 0 {
		if first, ok := parmsArr[0].(pdfDict); ok {
			decoded, err = applyDecodeParms(decoded, first)
			if err != nil {
				return nil, err
			}
		}
	}

	return decoded, nil
}

func extractFilters(val pdfVal) ([]string, error) {
	if val == nil {
		return nil, nil
	}
	switch v := val.(type) {
	case pdfName:
		return []string{string(v)}, nil
	case pdfArray:
		out := make([]string, 0, len(v))
		for _, item := range v {
			name, ok := item.(pdfName)
			if !ok {
				return nil, errors.New("non-name entry in /Filter array")
			}
			out = append(out, string(name))
		}
		return out, nil
	default:
		return nil, errors.New("unexpected /Filter type")
	}
}

func applyDecodeParms(data []byte, parms pdfDict) ([]byte, error) {
	predVal, ok := parms["Predictor"].(int64)
	if !ok || predVal <= 1 {
		return data, nil
	}
	if predVal < 10 || predVal > 15 {
		return nil, fmt.Errorf("unsupported predictor %d", predVal)
	}

	cols := int64(1)
	if c, ok := parms["Columns"].(int64); ok && c > 0 {
		cols = c
	}
	colors := int64(1)
	if c, ok := parms["Colors"].(int64); ok && c > 0 {
		colors = c
	}
	bpc := int64(8)
	if b, ok := parms["BitsPerComponent"].(int64); ok && b > 0 {
		bpc = b
	}

	bpp := max(int((colors*bpc+7)/8), 1)
	rowBytes := int((cols*colors*bpc + 7) / 8)
	if rowBytes <= 0 || rowBytes > pdfMaxStreamBytes {
		return nil, errors.New("invalid PNG predictor row width")
	}
	stride := 1 + rowBytes
	if len(data)%stride != 0 {
		return nil, errors.New("stream length not aligned to PNG predictor row stride")
	}

	rows := len(data) / stride
	out := make([]byte, rows*rowBytes)
	prev := make([]byte, rowBytes)

	for r := range rows {
		src := data[r*stride : (r+1)*stride]
		filter := src[0]
		row := src[1:]
		dst := out[r*rowBytes : (r+1)*rowBytes]

		switch filter {
		case 0: // None
			copy(dst, row)
		case 1: // Sub
			for i := range rowBytes {
				left := byte(0)
				if i >= bpp {
					left = dst[i-bpp]
				}
				dst[i] = row[i] + left
			}
		case 2: // Up
			for i := range rowBytes {
				dst[i] = row[i] + prev[i]
			}
		case 3: // Average
			for i := range rowBytes {
				var left byte
				if i >= bpp {
					left = dst[i-bpp]
				}
				up := prev[i]
				// The floor of the mean, without leaving byte arithmetic.
				dst[i] = row[i] + left/2 + up/2 + left&up&1
			}
		case 4: // Paeth
			for i := range rowBytes {
				a, b, c := byte(0), prev[i], byte(0)
				if i >= bpp {
					a = dst[i-bpp]
					c = prev[i-bpp]
				}
				dst[i] = row[i] + paethPredictor(a, b, c)
			}
		default:
			return nil, fmt.Errorf("unknown PNG row filter %d", filter)
		}

		copy(prev, dst)
	}

	return out, nil
}

func paethPredictor(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa := absInt(p - int(a))
	pb := absInt(p - int(b))
	pc := absInt(p - int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func readBigEndianUint(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = (v << 8) | uint64(c)
	}
	return v
}

func checkNotEncrypted(d pdfDict) error {
	enc, exists := d["Encrypt"]
	if !exists || enc == nil {
		return nil
	}
	if _, isNull := enc.(pdfNull); isNull {
		return nil
	}
	return pdf.ErrEncrypted
}

// --- Minimal PDF value types & lexer ---

type (
	pdfVal   any
	pdfName  string
	pdfDict  map[string]pdfVal
	pdfArray []pdfVal
	pdfRef   struct {
		obj int
		gen int
	}
	pdfNull struct{}
)

type pdfLexer struct {
	b   []byte
	pos int
}

func isPDFSpace(c byte) bool {
	return c == 0 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isPDFDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *pdfLexer) skipWS() {
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		if isPDFSpace(c) {
			l.pos++
			continue
		}
		if c == '%' {
			for l.pos < len(l.b) && l.b[l.pos] != '\n' && l.b[l.pos] != '\r' {
				l.pos++
			}
			continue
		}
		break
	}
}

func (l *pdfLexer) readKeyword() (string, bool) {
	l.skipWS()
	start := l.pos
	for l.pos < len(l.b) && !isPDFSpace(l.b[l.pos]) && !isPDFDelim(l.b[l.pos]) {
		l.pos++
	}
	if l.pos == start {
		return "", false
	}
	return string(l.b[start:l.pos]), true
}

func (l *pdfLexer) readInt() (int64, bool) {
	saved := l.pos
	tok, ok := l.readKeyword()
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(tok, 10, 64)
	if err != nil {
		l.pos = saved
		return 0, false
	}
	return n, true
}

func (l *pdfLexer) readName() (pdfName, bool) {
	l.skipWS()
	if l.pos >= len(l.b) || l.b[l.pos] != '/' {
		return "", false
	}
	l.pos++
	var out []byte
	for l.pos < len(l.b) && !isPDFSpace(l.b[l.pos]) && !isPDFDelim(l.b[l.pos]) {
		if l.b[l.pos] == '#' && l.pos+2 < len(l.b) {
			v, err := strconv.ParseUint(string(l.b[l.pos+1:l.pos+3]), 16, 8)
			if err == nil {
				out = append(out, byte(v))
				l.pos += 3
				continue
			}
		}
		out = append(out, l.b[l.pos])
		l.pos++
	}
	return pdfName(out), true
}

func (l *pdfLexer) readValue(depth int) (pdfVal, bool) {
	if depth > pdfMaxDictDepth {
		return nil, false
	}
	l.skipWS()
	if l.pos >= len(l.b) {
		return nil, false
	}

	c := l.b[l.pos]
	switch {
	case c == '<' && l.pos+1 < len(l.b) && l.b[l.pos+1] == '<':
		return l.readDict(depth + 1)
	case c == '<':
		return l.readHexString()
	case c == '(':
		return l.readLiteralString()
	case c == '[':
		return l.readArray(depth + 1)
	case c == '/':
		return l.readName()
	}

	saved := l.pos
	tok, ok := l.readKeyword()
	if !ok {
		return nil, false
	}

	switch tok {
	case "true":
		return true, true
	case "false":
		return false, true
	case "null":
		return pdfNull{}, true
	}

	if n, err := strconv.ParseInt(tok, 10, 64); err == nil {
		// Check for indirect reference: "<obj> <gen> R".
		afterFirst := l.pos
		if gen, okGen := l.readInt(); okGen && gen >= 0 {
			if kw, okR := l.readKeyword(); okR && kw == "R" {
				return pdfRef{obj: int(n), gen: int(gen)}, true
			}
		}
		l.pos = afterFirst
		return n, true
	}

	if f, err := strconv.ParseFloat(tok, 64); err == nil {
		return f, true
	}

	l.pos = saved
	return nil, false
}

func (l *pdfLexer) readDict(depth int) (pdfDict, bool) {
	l.pos += 2 // skip "<<"
	d := make(pdfDict)
	for {
		l.skipWS()
		if l.pos+1 < len(l.b) && l.b[l.pos] == '>' && l.b[l.pos+1] == '>' {
			l.pos += 2
			return d, true
		}
		if l.pos >= len(l.b) {
			return nil, false
		}
		name, ok := l.readName()
		if !ok {
			return nil, false
		}
		val, ok := l.readValue(depth)
		if !ok {
			return nil, false
		}
		d[string(name)] = val
	}
}

func (l *pdfLexer) readArray(depth int) (pdfArray, bool) {
	l.pos++ // skip '['
	var arr pdfArray
	for {
		l.skipWS()
		if l.pos >= len(l.b) {
			return nil, false
		}
		if l.b[l.pos] == ']' {
			l.pos++
			return arr, true
		}
		val, ok := l.readValue(depth)
		if !ok {
			return nil, false
		}
		arr = append(arr, val)
	}
}

func (l *pdfLexer) readLiteralString() (string, bool) {
	l.pos++ // skip '('
	start := l.pos
	nesting := 1
	for l.pos < len(l.b) && nesting > 0 {
		switch l.b[l.pos] {
		case '\\':
			l.pos += 2
		case '(':
			nesting++
			l.pos++
		case ')':
			nesting--
			l.pos++
		default:
			l.pos++
		}
	}
	if nesting != 0 {
		return "", false
	}
	return string(l.b[start : l.pos-1]), true
}

func (l *pdfLexer) readHexString() (string, bool) {
	l.pos++ // skip '<'
	start := l.pos
	for l.pos < len(l.b) && l.b[l.pos] != '>' {
		l.pos++
	}
	if l.pos >= len(l.b) {
		return "", false
	}
	s := string(l.b[start:l.pos])
	l.pos++ // skip '>'
	return s, true
}
