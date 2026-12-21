package cmd

import (
	"reflect"
	"strings"
	"testing"
)

func Test_checkArgs(t *testing.T) {
	tests := []struct {
		name       string
		args       string
		wantFormat string
		wantArgs   []string
		wantOK     bool
	}{
		{"Text", "check -- delete pod x", "text", []string{"delete", "pod", "x"}, true},
		{"JSON", "check -o json -- delete pod x", "json", []string{"delete", "pod", "x"}, true},
		{"JSONEquals", "check --output=json -- get pods", "json", []string{"get", "pods"}, true},
		{"Empty", "check --", "text", []string{}, true},
		{"CheckPlugin", "check pods", "", nil, false},
		{"CheckPluginWithDashDash", "check pods -- x", "", nil, false},
		{"OtherVerb", "delete pod check -- x", "", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format, args, ok := checkArgs(strings.Fields(tt.args))
			if format != tt.wantFormat || ok != tt.wantOK || !reflect.DeepEqual(args, tt.wantArgs) {
				t.Errorf("checkArgs(%q) = %q, %q, %v", tt.args, format, args, ok)
			}
		})
	}
}
