package safe

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func Test_parseCommands(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  commandSet
	}{
		{name: "EnvOneValue", value: "one", want: commandSet{"one": true}},
		{name: "EnvManyValues", value: "one,two,three", want: commandSet{"one": true, "two": true, "three": true}},
		{name: "EnvNoValues", value: "", want: nil},
		{name: "EnvEndInComma", value: "one,", want: commandSet{"one": true}},
		{name: "EnvSpaces", value: "one, two", want: commandSet{"one": true, "two": true}},
		{name: "File", value: filepath.Join("testdata", "valid-commands.txt"), want: commandSet{"get": true, "list": true, "version": true}},
		{name: "Directory", value: "testdata", want: commandSet{"testdata": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(KubectlSafeCommands, tt.value)
			got, err := parseCommands(KubectlSafeCommands)
			if err != nil {
				t.Fatalf("parseCommands() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseCommands() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_isCommandSafe(t *testing.T) {
	tests := []struct {
		name      string
		args      string
		safeEnv   string
		unsafeEnv string
		lists     CommandLists
		want      bool
	}{
		{name: "DefaultSafe", args: "get pods", want: true},
		{name: "DefaultUnsafe", args: "delete pod x", want: false},
		{name: "Help", args: "help", want: true},
		{name: "Events", args: "events", want: true},
		{name: "Wait", args: "wait --for=condition=Ready pod/x", want: true},
		{name: "PortForward", args: "port-forward svc/x 80", want: true},
		{name: "RolloutStatus", args: "rollout status deploy/x", want: true},
		{name: "RolloutRestart", args: "rollout restart deploy/x", want: false},
		{name: "RolloutSubcommandHidden", args: "rollout --field-manager status restart deploy/x", want: false},
		{name: "AuthCanI", args: "auth can-i get pods", want: true},
		{name: "AuthReconcile", args: "auth reconcile -f x.yaml", want: false},
		{name: "ConfigSafeAdds", args: "scale deploy/x --replicas=2", lists: CommandLists{Safe: []string{"scale"}}, want: true},
		{name: "ConfigUnsafeRemoves", args: "get pods", lists: CommandLists{Unsafe: []string{"get"}}, want: false},
		{name: "ConfigUnsafeCoversSubcommands", args: "rollout status deploy/x", lists: CommandLists{Unsafe: []string{"rollout"}}, want: false},
		{name: "SafeEnvReplacesDefaults", args: "get pods", safeEnv: "version", want: false},
		{name: "SafeEnvReplacesSubcommands", args: "rollout status deploy/x", safeEnv: "version", want: false},
		{name: "SafeEnvAllows", args: "delete pod x", safeEnv: "delete", want: true},
		{name: "UnsafeEnvListed", args: "delete pod x", unsafeEnv: "delete", want: false},
		{name: "UnsafeEnvUnlisted", args: "delete pod x", unsafeEnv: "apply", want: true},
		{name: "UnsafeEnvWithValueFlag", args: "--request-timeout 5s delete pod x", unsafeEnv: "delete", want: false},
		{name: "UnsafeEnvWinsOverSafeEnv", args: "get pods", safeEnv: "get", unsafeEnv: "get", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(KubectlSafeCommands, tt.safeEnv)
			t.Setenv(KubectlUnsafeCommands, tt.unsafeEnv)
			got, err := isCommandSafe(Parse(strings.Fields(tt.args)), tt.lists)
			if err != nil {
				t.Fatalf("isCommandSafe() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("isCommandSafe(%q) = %v, want %v", tt.args, got, tt.want)
			}
		})
	}
}
