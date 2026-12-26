package applications

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalog.json
var snapshot string

func Catalog() json.RawMessage {
	return json.RawMessage(snapshot)
}
