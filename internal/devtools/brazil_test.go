package devtools

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestCPFCheckDigits(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]bool{
		"529.982.247-25": true, "529.982.247-24": false, "111.111.111-11": false, "123": false,
	} {
		if got := CPFValid(in); got != want {
			t.Errorf("CPFValid(%q) = %v", in, got)
		}
	}

	if got := CPFFormat("52998224725"); got != "529.982.247-25" {
		t.Errorf("CPFFormat = %s", got)
	}

	for range 200 {
		if c := CPFGenerate(); !CPFValid(c) {
			t.Fatalf("generated CPF %s is not valid", c)
		}
	}
}

func TestCNPJCheckDigitsNumericAndAlphanumeric(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]bool{
		"11.222.333/0001-81": true, "11.222.333/0001-82": false,
		// The example the Receita Federal publishes for the alphanumeric format.
		"12.ABC.345/01DE-35": true, "12.abc.345/01de-35": true,
		"00000000000000": false, "11222333000181x": false,
	} {
		if got := CNPJValid(in); got != want {
			t.Errorf("CNPJValid(%q) = %v", in, got)
		}
	}

	if got := CNPJFormat("11222333000181"); got != "11.222.333/0001-81" {
		t.Errorf("CNPJFormat = %s", got)
	}

	for range 200 {
		for _, alnum := range []bool{false, true} {
			if c := CNPJGenerate(alnum); !CNPJValid(c) {
				t.Fatalf("generated CNPJ %s is not valid", c)
			}
		}
	}
}

func TestACEPIsEightDigits(t *testing.T) {
	t.Parallel()

	if got, ok := CEPNormalize("01310-100"); !ok || got != "01310100" {
		t.Errorf("CEPNormalize = %q %v", got, ok)
	}

	if _, ok := CEPNormalize("1234"); ok {
		t.Error("four digits accepted")
	}
}

func TestAFakePersonHasAValidCPFAndADocumentationOnlyEmail(t *testing.T) {
	t.Parallel()

	today := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)

	for _, p := range FakePeople(200, today) {
		if !CPFValid(p.CPF) || !strings.HasSuffix(p.Email, "@example.com") {
			t.Fatalf("person = %+v", p)
		}

		if !regexp.MustCompile(`^[a-z]+\.[a-z]+\d{3}@example\.com$`).MatchString(p.Email) {
			t.Fatalf("email = %s", p.Email)
		}

		if year := p.BirthDate[:4]; year < "1959" || year > "2008" {
			t.Fatalf("birth date = %s", p.BirthDate)
		}

		if !regexp.MustCompile(`^\(\d\d\) 9\d{4}-\d{4}$`).MatchString(p.Phone) ||
			!regexp.MustCompile(`^\d{5}-\d{3}$`).MatchString(p.Address.CEP) {
			t.Fatalf("phone = %s, cep = %s", p.Phone, p.Address.CEP)
		}
	}
}

func TestPeopleAreWrittenAsTheWebWritesThem(t *testing.T) {
	t.Parallel()

	p := Person{
		Name: "João Silva", Email: "joao.silva100@example.com", CPF: "529.982.247-25",
		BirthDate: "1990-01-02", Phone: "(11) 91234-5678",
		Address: Address{Street: "Rua da Paz", Number: 7, City: "São Paulo", State: "SP", CEP: "01310-100"},
	}

	var back []Person
	if err := json.Unmarshal([]byte(PeopleJSON([]Person{p})), &back); err != nil || back[0] != p {
		t.Errorf("JSON round trip = %+v, %v", back, err)
	}

	want := "name,email,cpf,birthDate,phone,address_street,address_number,address_city,address_state,address_cep\n" +
		"João Silva,joao.silva100@example.com,529.982.247-25,1990-01-02,(11) 91234-5678,Rua da Paz,7,São Paulo,SP,01310-100"
	if got := PeopleCSV([]Person{p}); got != want {
		t.Errorf("CSV = %q, want %q", got, want)
	}

	if got := len(FakePeople(10_000, time.Now())); got != MaxPeople {
		t.Errorf("people = %d, want the limit %d", got, MaxPeople)
	}

	if got := len(FakePeople(0, time.Now())); got != 1 {
		t.Errorf("people = %d, want 1", got)
	}
}
