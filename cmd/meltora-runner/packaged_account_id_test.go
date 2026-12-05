package main

import (
	"math"
	"testing"
)

func TestParseAccountIDRejectsIDsOutsideThe32BitRange(t *testing.T) {
	for _, value := range []string{"-1", "4294967296", "abc"} {
		if _, err := parseAccountID(value); err == nil {
			t.Fatalf("parseAccountID(%q) accepted an invalid id", value)
		}
	}
	id, err := parseAccountID("4294967295")
	if err != nil || id != math.MaxUint32 {
		t.Fatalf("parseAccountID(max) = %d, %v", id, err)
	}
}

func TestServiceCredentialRefusesIDsOutsideThe32BitRange(t *testing.T) {
	for _, account := range []serviceAccount{
		{uid: -1, gid: 991},
		{uid: 995, gid: math.MaxUint32 + 1},
		{uid: 995, gid: 991, groups: []int{991, -5}},
	} {
		if _, err := serviceCredential(account); err == nil {
			t.Fatalf("serviceCredential(%+v) accepted an out-of-range id", account)
		}
	}
	credential, err := serviceCredential(serviceAccount{uid: 995, gid: 991, groups: []int{991, 998}})
	if err != nil {
		t.Fatal(err)
	}
	if credential.Uid != 995 || credential.Gid != 991 || len(credential.Groups) != 2 || credential.Groups[1] != 998 {
		t.Fatalf("credential = %+v", credential)
	}
}
