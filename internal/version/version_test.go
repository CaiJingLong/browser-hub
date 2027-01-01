package version

import "testing"

func TestRelease(t *testing.T) {
	if !number.MatchString(Current) || !newer("0.10.0", "0.9.9") || newer("0.0.1", "0.0.2") {
		t.Fatal("version ordering")
	}
	for _, tc := range []struct{ path, status string }{
		{"", "unpublished"}, {"/tag/v" + Current, "current"}, {"/tag/v99999.0.0", "available"},
	} {
		r, err := release(Repo + "/releases" + tc.path)
		if err != nil || r.Status != tc.status {
			t.Fatal(r, err)
		}
	}
	for _, bad := range []string{"https://invalid.example/", Repo + "/releases/tag/v2.0.0/extra", Repo + "/releases/tag/v0.1"} {
		if _, err := release(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}
