package desktopui

import (
	"testing"

	"github.com/AlexGalhardo/transylo/app/catalog"
)

func TestCatalogLoadsRealToolsAndMetadata(t *testing.T) {
	entries := LoadCatalog()
	if len(entries) < 10 {
		t.Fatalf("expected full catalog from app/catalog, got only %d tools", len(entries))
	}

	var foundImageConvert, foundDownload bool
	for _, e := range entries {
		if e.Name == "image-convert" {
			foundImageConvert = true
			if e.Online {
				t.Error("image-convert must be offline")
			}
			if !e.NativeReady {
				t.Error("image-convert must be marked NativeReady in slice 1")
			}
			if e.RouteSrc == "" || e.RouteDst == "" {
				t.Errorf("image-convert route missing: %q -> %q", e.RouteSrc, e.RouteDst)
			}
		}

		if e.Name == "video-download" {
			foundDownload = true
			if !e.Online {
				t.Error("video-download must be flagged Online")
			}
		}
	}

	if !foundImageConvert {
		t.Fatal("image-convert missing from loaded catalog")
	}
	if !foundDownload {
		t.Fatal("video-download missing from loaded catalog")
	}
}

func TestCatalogSearchAndCategoryFiltering(t *testing.T) {
	entries := LoadCatalog()

	webp := FilterCatalog(entries, "", "webp")
	if len(webp) == 0 {
		t.Fatal("expected tools matching 'webp'")
	}

	foundIC := false
	for _, e := range webp {
		if e.Name == "image-convert" {
			foundIC = true
		}
	}
	if !foundIC {
		t.Error("expected image-convert in 'webp' search results")
	}

	imagesOnly := FilterCatalog(entries, catalog.GroupImages, "")
	if len(imagesOnly) == 0 {
		t.Fatal("expected tools in Images category")
	}
	for _, e := range imagesOnly {
		if e.Group != catalog.GroupImages {
			t.Errorf("unexpected group %q in Images filter", e.Group)
		}
	}

	groups := GroupCatalog(imagesOnly)
	if len(groups) != 1 || groups[0].Group != catalog.GroupImages {
		t.Fatalf("unexpected grouped result: %+v", groups)
	}
}
