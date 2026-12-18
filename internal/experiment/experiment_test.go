package experiment

import (
	"reflect"
	"testing"
)

func TestEnabled(t *testing.T) {
	t.Setenv(Env, "")
	if Enabled(GmailOAuth) != Released(GmailOAuth) {
		t.Fatal("with no variable, only released features are on")
	}
	for _, v := range []string{"gmail-oauth", " Gmail-OAuth ", "other,gmail-oauth", "x gmail-oauth", "all"} {
		t.Setenv(Env, v)
		if !Enabled(GmailOAuth) {
			t.Errorf("%q: gmail-oauth off", v)
		}
	}
	t.Setenv(Env, "gmail")
	if !Released(GmailOAuth) && Enabled(GmailOAuth) {
		t.Error("a partial name must not match")
	}
	if Enabled("no-such-feature") {
		t.Error("unknown feature on")
	}
}

func TestActive(t *testing.T) {
	t.Setenv(Env, "all")
	want := []string(nil)
	if !Released(GmailOAuth) {
		want = []string{GmailOAuth}
	}
	if got := Active(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Active = %v, want %v", got, want)
	}
}
