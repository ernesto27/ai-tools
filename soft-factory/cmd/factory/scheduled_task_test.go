package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"soft-factory/internal/schedule"
)

func TestScheduledTaskCreateEditAndDelete(t *testing.T) {
	const cfg = `{"agentSandbox":{"run":{"filePrompt":["default.txt"]}}}`
	const prompt = "cron task.txt"
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, factoryConfigFile), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Chdir(project)
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	const fakeCrontab = `#!/bin/sh
table=${0%/*}/table
case "$1" in
  -l)
    if [ -f "$table" ]; then
      /bin/cat "$table"
    else
      printf '%s\n' '15 2 * * * /usr/local/bin/backup'
    fi
    ;;
  -) /bin/cat > "$table" ;;
  *) exit 2 ;;
esac
`
	for name, contents := range map[string]string{
		"crontab":          fakeCrontab,
		"software-factory": "#!/bin/sh\nexit 0\n",
		"agent-sandbox":    "#!/bin/sh\nexit 0\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	var output bytes.Buffer
	cmd := newRootCmd(func(workflowOptions) error {
		t.Fatal("create invoked the workflow")
		return nil
	})
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"scheduled-task", "create", "--name", "weekday-morning", "--cron", "30 8 * * 1-5", "--file", prompt})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `Created schedule "weekday-morning"`) {
		t.Fatalf("unexpected output: %s", &output)
	}

	table, err := os.ReadFile(filepath.Join(dir, "table"))
	if err != nil {
		t.Fatal(err)
	}
	scheduleDir := filepath.Join(dir, ".config", "software-factory", "scheduled-tasks")
	wantJob := fmt.Sprintf("30 8 * * 1-5 (cd '%s' && PATH='%s'\"${PATH:+:$PATH}\" '%s' --file '%s') >> '%s' 2>&1\n",
		project, dir, filepath.Join(dir, "software-factory"), filepath.Join(project, prompt), filepath.Join(scheduleDir, "cron-output.log"))
	wantTable := "15 2 * * * /usr/local/bin/backup\n# BEGIN SOFT FACTORY\n" + wantJob + "# END SOFT FACTORY\n"
	if string(table) != wantTable {
		t.Fatalf("installed crontab = %q, want %q", table, wantTable)
	}

	const updatedPrompt = "updated cron task.txt"
	output.Reset()
	edit := newRootCmd(func(workflowOptions) error {
		t.Fatal("edit invoked the workflow")
		return nil
	})
	edit.SetOut(&output)
	edit.SetArgs([]string{"scheduled-task", "edit", "--name", "weekday-morning", "--file", updatedPrompt})
	if err := edit.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `Updated schedule "weekday-morning"`) {
		t.Fatalf("unexpected output: %s", &output)
	}
	table, err = os.ReadFile(filepath.Join(dir, "table"))
	if err != nil {
		t.Fatal(err)
	}
	wantTable = strings.Replace(wantTable, filepath.Join(project, prompt), filepath.Join(project, updatedPrompt), 1)
	if string(table) != wantTable {
		t.Fatalf("edited crontab = %q, want %q", table, wantTable)
	}
	data, err := os.ReadFile(filepath.Join(scheduleDir, "cron.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tasks schedule.ScheduledTasks
	if err := json.Unmarshal(data, &tasks); err != nil {
		t.Fatal(err)
	}
	wantTask := schedule.ScheduledTask{Name: "weekday-morning", Cron: "30 8 * * 1-5", FilePrompt: updatedPrompt}
	if got := tasks[project]; len(got) != 1 || got[0] != wantTask {
		t.Fatalf("saved tasks = %+v, want [%+v]", got, wantTask)
	}

	output.Reset()
	deleteCmd := newRootCmd(func(workflowOptions) error {
		t.Fatal("delete invoked the workflow")
		return nil
	})
	deleteCmd.SetOut(&output)
	deleteCmd.SetArgs([]string{"scheduled-task", "delete", "--name", "weekday-morning"})
	if err := deleteCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `Deleted schedule "weekday-morning"`) {
		t.Fatalf("unexpected output: %s", &output)
	}
	table, err = os.ReadFile(filepath.Join(dir, "table"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "15 2 * * * /usr/local/bin/backup\n"; string(table) != want {
		t.Fatalf("crontab after delete = %q, want %q", table, want)
	}
}

func TestScheduledTaskConfigSelection(t *testing.T) {
	if testing.Short() {
		t.Skip("executes an installed cron command with a shell fixture")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "project")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)

	for name, script := range map[string]string{
		"crontab": `#!/bin/sh
table=${0%/*}/table
case "$1" in
  -l) if [ -f "$table" ]; then /bin/cat "$table"; fi ;;
  -) /bin/cat > "$table" ;;
  *) exit 2 ;;
esac
`,
		"software-factory": `#!/bin/sh
printf '%s\n' "$PWD" "$@"
/bin/cat "$2"
`,
		"agent-sandbox": "#!/bin/sh\nexit 0\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	const cron = "30 8 * * 1-5"
	const cfg = `{"agentSandbox":{}}`
	const updatedCfg = `{"agentSandbox":{},"documents":[]}`
	custom := dir + "/./team's config.json"
	replacement := filepath.Join(dir, "other config.json")
	invalid := filepath.Join(dir, "invalid.json")
	unsafe := filepath.Join(dir, "config%backup.json")
	for path, content := range map[string]string{
		custom: cfg, replacement: cfg, unsafe: cfg, invalid: `{"agentSandbox":`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	invoke := func(args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		cmd := newRootCmd(func(workflowOptions) error {
			t.Fatal("schedule command invoked the workflow")
			return nil
		})
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(append([]string{"scheduled-task"}, args...))
		err := cmd.Execute()
		return out.String(), err
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	assertSelection := func(want string) {
		t.Helper()
		out, err := invoke("list", "--path", repo)
		if err != nil {
			t.Fatal(err)
		}
		var rows []map[string]json.RawMessage
		if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 {
			t.Fatalf("list = %q, error = %v", out, err)
		}
		raw, exists := rows[0]["configPath"]
		if want == "" {
			if exists {
				t.Fatalf("default unexpectedly has configPath %s", raw)
			}
			return
		}
		var got string
		if err := json.Unmarshal(raw, &got); err != nil || got != want {
			t.Fatalf("configPath = %s, want %q, error = %v", raw, want, err)
		}
	}

	createArgs := []string{"create", "--name", "weekday", "--file", "task.txt", "--cron", cron}
	if _, err := invoke(createArgs...); err == nil || !strings.Contains(err.Error(), factoryConfigFile) {
		t.Fatalf("create without a repository default returned %v", err)
	}
	if _, err := invoke(append(createArgs, "--config", custom)...); err != nil {
		t.Fatal(err)
	}
	assertSelection(custom)

	registryDir := filepath.Join(dir, ".config", "software-factory", "scheduled-tasks")
	registryPath := filepath.Join(registryDir, "cron.json")
	tablePath := filepath.Join(dir, "table")
	originalRegistry, originalTable := read(registryPath), read(tablePath)
	editArgs := []string{"edit", "--name", "weekday", "--file", "updated.txt"}

	for _, tc := range []struct {
		name  string
		flags []string
		want  string
	}{
		{"empty", []string{"--config="}, "non-empty file path"},
		{"relative", []string{"--config", "local.json"}, "absolute file path"},
		{"missing", []string{"--config", filepath.Join(dir, "missing.json")}, "read factory configuration"},
		{"invalid", []string{"--config", invalid}, "parse factory configuration"},
		{"cron unsafe", []string{"--config", unsafe}, "unsupported path for cron"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, args := range [][]string{createArgs, editArgs} {
				if _, err := invoke(append(args, tc.flags...)...); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("%s returned %v, want %q", args[0], err, tc.want)
				}
			}
			if read(registryPath) != originalRegistry || read(tablePath) != originalTable {
				t.Fatal("invalid config changed the registry or crontab")
			}
		})
	}

	if _, err := invoke(append(editArgs, "--config", custom, "--default-config")...); err == nil ||
		!strings.Contains(err.Error(), "default-config") || !strings.Contains(err.Error(), "config") {
		t.Fatalf("edit with both config flags returned %v", err)
	}
	if read(registryPath) != originalRegistry || read(tablePath) != originalTable {
		t.Fatal("conflicting flags changed the registry or crontab")
	}

	if _, err := invoke(editArgs...); err != nil {
		t.Fatal(err)
	}
	assertSelection(custom)

	if _, err := invoke(append(editArgs, "--config", replacement)...); err != nil {
		t.Fatal(err)
	}
	assertSelection(replacement)
	if _, err := invoke(append(editArgs, "--config", custom)...); err != nil {
		t.Fatal(err)
	}
	assertSelection(custom)

	if err := os.WriteFile(custom, []byte(updatedCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, factoryConfigFile)); !os.IsNotExist(err) {
		t.Fatalf("expected no repository default, got %v", err)
	}
	line := strings.Split(read(tablePath), "\n")[1]
	job, ok := strings.CutPrefix(line, cron+" ")
	if !ok {
		t.Fatalf("unexpected cron line %q", line)
	}
	cmd := exec.Command("/bin/sh", "-c", job)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run installed command: %v, output %q", err, out)
	}
	wantLog := strings.Join([]string{repo, "--config", custom, "--file",
		filepath.Join(repo, "updated.txt"), updatedCfg}, "\n")
	if got := read(filepath.Join(registryDir, "cron-output.log")); got != wantLog {
		t.Fatalf("cron output = %q, want %q", got, wantLog)
	}

	if err := os.Remove(custom); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(editArgs...); err != nil {
		t.Fatal(err)
	}
	assertSelection(custom)
	if _, err := invoke(append(editArgs, "--default-config")...); err != nil {
		t.Fatal(err)
	}
	assertSelection("")
	if strings.Contains(read(tablePath), " --config ") {
		t.Fatal("reset left --config in the installed crontab")
	}
}

func TestScheduledTaskCreateRequiresFlags(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{"missing name", []string{"--cron", "30 8 * * 1-5", "--file", "task.txt"}, `required flag(s) "name" not set`},
		{"missing cron", []string{"--name", "weekday-morning", "--file", "task.txt"}, `required flag(s) "cron" not set`},
		{"missing file", []string{"--name", "weekday-morning", "--cron", "30 8 * * 1-5"}, `required flag(s) "file" not set`},
		{"blank name", []string{"--name", " ", "--cron", "30 8 * * 1-5", "--file", "task.txt"}, "require non-empty values"},
		{"blank file", []string{"--name", "weekday-morning", "--cron", "30 8 * * 1-5", "--file", " "}, "--file requires a non-empty file path"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := newRootCmd(func(workflowOptions) error {
				t.Fatal("create invoked the workflow")
				return nil
			})
			cmd.SetArgs(append([]string{"scheduled-task", "create"}, test.args...))
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Execute() = %v, want a message containing %q", err, test.want)
			}
		})
	}
}

func TestScheduledTaskList(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	t.Chdir(dir)

	registryDir := filepath.Join(dir, ".config", "software-factory", "scheduled-tasks")
	if err := os.MkdirAll(registryDir, 0o700); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "project with spaces")
	tasks := schedule.ScheduledTasks{
		repo: {
			{Name: "pending", FilePrompt: "task.txt", Cron: "30 8 * * 1-5"},
			{Name: "legacy", FilePrompt: "old.txt"},
		},
		filepath.Join(dir, "other"): {{Name: "other", FilePrompt: "other.txt", Cron: "0 9 * * *"}},
	}
	data, err := json.Marshal(tasks)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(registryDir, "cron.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	const wantSchedules = `[{"name":"pending","filePrompt":"task.txt","cron":"30 8 * * 1-5"},{"name":"legacy","filePrompt":"old.txt"}]`

	for _, test := range []struct {
		name       string
		args       []string
		wantOutput string
		wantErr    string
	}{
		{name: "absolute", args: []string{"--path", repo}, wantOutput: wantSchedules},
		{name: "relative", args: []string{"--path", "project with spaces/"}, wantOutput: wantSchedules},
		{name: "no schedules", args: []string{"--path", "unknown"}, wantOutput: "[]"},
		{name: "missing path", wantErr: `required flag(s) "path" not set`},
		{name: "blank path", args: []string{"--path", " "}, wantErr: "--path requires a non-empty repository path"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			cmd := newRootCmd(func(workflowOptions) error {
				t.Fatal("list invoked the workflow")
				return nil
			})
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			cmd.SetArgs(append([]string{"scheduled-task", "list"}, test.args...))
			err := cmd.Execute()
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("Execute() = %v, want a message containing %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := output.String(); got != test.wantOutput+"\n" {
				t.Fatalf("list output = %q, want %q", got, test.wantOutput+"\n")
			}
		})
	}
}
