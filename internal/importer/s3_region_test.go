package importer

import (
	"strings"
	"testing"
)

func TestCheckRegion(t *testing.T) {
	ok := []struct{ region, endpoint string }{
		{"", ""},
		{"ap-northeast-2", ""},
		{"us-gov-west-1", ""},
		{"us-isob-east-1", ""},
		{"cn-northwest-1", ""},
		{"eusc-de-east-1", ""},
		{"ap-southeast-9", ""}, // future region: shape is enough
		{"ap-northeast-02", "https://minio.local"},
		{"garage", "http://localhost:3900"},
	}
	for _, c := range ok {
		if err := CheckRegion(c.region, c.endpoint); err != nil {
			t.Errorf("CheckRegion(%q, %q) = %v, want nil", c.region, c.endpoint, err)
		}
	}

	bad := []struct{ region, suggestion string }{
		{"ap-northeast-02", `"ap-northeast-2"`},
		{"AP-NORTHEAST-2", `"ap-northeast-2"`},
		{"ap_northeast_2", `"ap-northeast-2"`},
		{"us-east-001", `"us-east-1"`},
		{"seoul", "ap-northeast-2"},
		{"ap-northeast", "ap-northeast-2"},
		{"ap-northeast-0", "ap-northeast-2"},
	}
	for _, c := range bad {
		err := CheckRegion(c.region, "")
		if err == nil {
			t.Errorf("CheckRegion(%q) = nil, want error", c.region)
			continue
		}
		if !strings.Contains(err.Error(), c.suggestion) {
			t.Errorf("CheckRegion(%q) = %q, want it to mention %s", c.region, err, c.suggestion)
		}
	}
}
