package previewdraft

import (
	"reflect"
	"testing"
)

func TestParseEnvFileKeepsKeysOnly(t *testing.T) {
	content := "# comment\n\nexport DATABASE_URL=postgres://u:p@h/db\nEMPTY=\nQUOTED_EMPTY=\"\"\nSINGLE_EMPTY=''\nSPACED = value\nlowercase=x\n1BAD=x\nNO_EQUALS\nAPI_KEY=sk_live_sentinel\r\nDATABASE_URL=again\n  INDENTED=1\n"
	got := parseEnvFile([]byte(content))
	want := []envKey{
		{Name: "DATABASE_URL", HasValue: true},
		{Name: "EMPTY"},
		{Name: "QUOTED_EMPTY"},
		{Name: "SINGLE_EMPTY"},
		{Name: "SPACED", HasValue: true},
		{Name: "API_KEY", HasValue: true},
		{Name: "INDENTED", HasValue: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}
