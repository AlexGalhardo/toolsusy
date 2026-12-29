package devtools

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MaxPeople is the most people one run invents.
const MaxPeople = 200

// Person is an invented person, for test data.
type Person struct {
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	CPF       string  `json:"cpf"`
	BirthDate string  `json:"birthDate"`
	Phone     string  `json:"phone"`
	Address   Address `json:"address"`
}

// Address is where an invented person lives.
type Address struct {
	Street string `json:"street"`
	Number int    `json:"number"`
	City   string `json:"city"`
	State  string `json:"state"`
	CEP    string `json:"cep"`
}

var (
	firstNames = []string{
		"Ana", "Bruno", "Camila", "Daniel", "Eduarda", "Felipe", "Gabriela", "Henrique", "Isabela", "João",
		"Karen", "Lucas", "Mariana", "Nicolas", "Olívia", "Pedro", "Rafaela", "Sofia", "Thiago", "Vitória",
	}
	lastNames = []string{
		"Almeida", "Barbosa", "Cardoso", "Dias", "Ferreira", "Gomes", "Lima", "Martins", "Nascimento",
		"Oliveira", "Pereira", "Ribeiro", "Santos", "Silva", "Souza", "Teixeira",
	}
	places = []struct{ city, uf, ddd, cep string }{
		{"São Paulo", "SP", "11", "01"},
		{"Rio de Janeiro", "RJ", "21", "20"},
		{"Belo Horizonte", "MG", "31", "30"},
		{"Curitiba", "PR", "41", "80"},
		{"Porto Alegre", "RS", "51", "90"},
		{"Salvador", "BA", "71", "40"},
		{"Recife", "PE", "81", "50"},
		{"Brasília", "DF", "61", "70"},
	}
	streets = []string{
		"Rua das Flores", "Avenida Brasil", "Rua da Paz", "Rua Sete de Setembro", "Avenida Paulista",
		"Rua XV de Novembro",
	}
	// unaccented spells the accented letters of the names above.
	unaccented = strings.NewReplacer("ã", "a", "í", "i", "ó", "o")
)

func pick[T any](list []T) T { return list[randomInt(len(list))] }

// fakePerson invents one person. The email uses example.com, which is reserved
// for documentation, so a seed row can never reach a real inbox.
func fakePerson(today time.Time) Person {
	first, last, place := pick(firstNames), pick(lastNames), pick(places)
	year := today.Year() - 18 - randomInt(50)

	return Person{
		Name: first + " " + last,
		Email: fmt.Sprintf("%s.%s%d@example.com", unaccented.Replace(strings.ToLower(first)),
			unaccented.Replace(strings.ToLower(last)), randomInt(900)+100),
		CPF:       CPFFormat(CPFGenerate()),
		BirthDate: fmt.Sprintf("%d-%02d-%02d", year, randomInt(12)+1, randomInt(28)+1),
		Phone:     fmt.Sprintf("(%s) 9%04d-%04d", place.ddd, randomInt(10000), randomInt(10000)),
		Address: Address{
			Street: pick(streets),
			Number: randomInt(2000) + 1,
			City:   place.city,
			State:  place.uf,
			CEP:    fmt.Sprintf("%s%03d-%03d", place.cep, randomInt(1000), randomInt(1000)),
		},
	}
}

// FakePeople invents between one and MaxPeople people.
func FakePeople(count int, today time.Time) []Person {
	out := make([]Person, min(max(count, 1), MaxPeople))
	for i := range out {
		out[i] = fakePerson(today)
	}

	return out
}

// PeopleJSON writes the people as indented JSON.
func PeopleJSON(people []Person) string {
	// Strings and integers always encode.
	b, err := json.MarshalIndent(people, "", "  ")
	if err != nil {
		return ""
	}

	return string(b)
}

// PeopleCSV writes one row per person, the address spread over columns.
func PeopleCSV(people []Person) string {
	cell := func(s string) string {
		if strings.ContainsAny(s, ",\"\r\n") {
			return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
		}

		return s
	}
	rows := []string{
		"name,email,cpf,birthDate,phone,address_street,address_number,address_city,address_state,address_cep",
	}

	for i := range people {
		p := &people[i]
		values := []string{
			p.Name, p.Email, p.CPF, p.BirthDate, p.Phone,
			p.Address.Street, strconv.Itoa(p.Address.Number), p.Address.City, p.Address.State, p.Address.CEP,
		}
		for i, v := range values {
			values[i] = cell(v)
		}

		rows = append(rows, strings.Join(values, ","))
	}

	return strings.Join(rows, "\n")
}
