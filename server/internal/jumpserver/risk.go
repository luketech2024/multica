package jumpserver

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// RequiresReview recognizes bounded diagnostic commands. Unrecognized programs,
// shell expansion and executable scripts retain the independent review path.
func RequiresReview(request Request) bool {
	if request.Command == "" {
		return request.Type != "logs"
	}
	return !readOnlyShell(request.Command)
}

func readOnlyShell(command string) bool {
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil || len(file.Stmts) == 0 {
		return false
	}
	safe := true
	syntax.Walk(file, func(node syntax.Node) bool {
		if !safe {
			return false
		}
		switch node := node.(type) {
		case *syntax.Stmt:
			safe = !node.Background && !node.Coprocess
		case *syntax.Redirect:
			target, literal := literalWord(node.Word)
			safe = literal && (node.Op == syntax.RdrIn || target == "/dev/null" || (node.Op == syntax.DplOut && (target == "1" || target == "2")))
		case *syntax.CallExpr:
			if len(node.Assigns) > 0 || len(node.Args) == 0 {
				safe = false
				break
			}
			args := make([]string, 0, len(node.Args))
			for _, word := range node.Args {
				value, literal := literalWord(word)
				if !literal {
					safe = false
					return false
				}
				args = append(args, value)
			}
			safe = readOnlyCommand(args)
		case *syntax.File, *syntax.BinaryCmd, *syntax.Subshell, *syntax.Block,
			*syntax.Word, *syntax.Lit, *syntax.SglQuoted, *syntax.DblQuoted, *syntax.Comment, nil:
		default:
			safe = false
		}
		return safe
	})
	return safe
}

func literalWord(word *syntax.Word) (string, bool) {
	if word == nil {
		return "", false
	}
	var value strings.Builder
	for _, part := range word.Parts {
		switch part := part.(type) {
		case *syntax.Lit:
			if strings.ContainsAny(part.Value, "\\*?[") {
				return "", false
			}
			value.WriteString(part.Value)
		case *syntax.SglQuoted:
			if part.Dollar {
				return "", false
			}
			value.WriteString(part.Value)
		case *syntax.DblQuoted:
			for _, nested := range part.Parts {
				literal, ok := nested.(*syntax.Lit)
				if !ok || strings.Contains(literal.Value, "\\") {
					return "", false
				}
				value.WriteString(literal.Value)
			}
		default:
			return "", false
		}
	}
	return value.String(), true
}

func readOnlyCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	name := args[0]
	if strings.Contains(name, "/") {
		if !slices.Contains([]string{"/bin", "/usr/bin", "/sbin", "/usr/sbin"}, path.Dir(name)) {
			return false
		}
		name = path.Base(name)
	}
	args = args[1:]
	switch name {
	case "cat", "head", "tail", "grep", "ls", "pwd", "whoami", "id", "uname", "uptime", "nproc", "lscpu", "free", "df", "du", "ps", "lsblk", "wc", "echo", "true", "false":
		return true
	case "ss":
		for _, arg := range args {
			if (strings.HasPrefix(arg, "--") && strings.HasPrefix("--kill", arg)) || (strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "K")) {
				return false
			}
		}
		return true
	case "hostname":
		return len(args) == 0 || (len(args) == 1 && slices.Contains([]string{"-I", "-i", "-f", "-s", "-d", "--fqdn"}, args[0]))
	case "printf":
		return len(args) > 0 && !strings.HasPrefix(args[0], "-") && printfFormat.MatchString(args[0])
	case "find":
		for _, arg := range args {
			if slices.Contains([]string{"-exec", "-execdir", "-ok", "-okdir", "-delete", "-fprint", "-fprint0", "-fprintf", "-fls"}, arg) {
				return false
			}
		}
		return true
	case "sed":
		return len(args) >= 2 && args[0] == "-n" && sedPrint.MatchString(args[1]) && allFileOperands(args[2:])
	case "journalctl":
		for _, arg := range args {
			flag, _, _ := strings.Cut(arg, "=")
			for _, mutation := range []string{"--vacuum-size", "--vacuum-time", "--vacuum-files", "--rotate", "--flush", "--sync", "--relinquish-var", "--smart-relinquish-var", "--setup-keys", "--update-catalog"} {
				if strings.HasPrefix(flag, "--") && strings.HasPrefix(mutation, flag) {
					return false
				}
			}
		}
		return true
	case "systemctl":
		return len(args) > 0 && slices.Contains([]string{"status", "show", "is-active", "is-enabled", "list-units", "list-unit-files"}, args[0])
	case "ip":
		for len(args) > 0 && slices.Contains([]string{"-brief", "-br", "-4", "-6", "-j"}, args[0]) {
			args = args[1:]
		}
		return len(args) > 0 && slices.Contains([]string{"address", "addr", "link", "route"}, args[0]) && (len(args) == 1 || args[1] == "show")
	case "docker":
		return readOnlyDocker(args)
	case "psql":
		return readOnlyPostgres(args)
	case "sh", "bash":
		return len(args) == 2 && args[0] == "-c" && readOnlyShell(args[1])
	default:
		return false
	}
}

var sedPrint = regexp.MustCompile(`^[0-9]+(,[0-9]+)?p$`)
var printfFormat = regexp.MustCompile(`^([^%]|%%|%[-+0-9.]*[sdf])+$`)

func allFileOperands(args []string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return false
		}
	}
	return true
}

func readOnlyDocker(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "ps", "inspect", "logs", "top", "port", "images", "version", "info", "stats":
		return true
	case "exec":
		args = args[1:]
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			switch args[0] {
			case "-u", "--user":
				if len(args) < 2 {
					return false
				}
				args = args[2:]
			case "-i", "-t", "-it":
				args = args[1:]
			default:
				return false
			}
		}
		return len(args) >= 2 && readOnlyCommand(args[1:])
	default:
		return false
	}
}

func readOnlyPostgres(args []string) bool {
	queries := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--command=") {
			if !readOnlySQL(strings.TrimPrefix(arg, "--command=")) {
				return false
			}
			queries++
			continue
		}
		if slices.Contains([]string{"--username", "--dbname", "--host", "--port", "-U", "-d", "-h", "-p"}, arg) {
			i++
			if i >= len(args) {
				return false
			}
			continue
		}
		if slices.Contains([]string{"--no-psqlrc", "--tuples-only", "--no-align", "--quiet"}, arg) {
			continue
		}
		if arg == "--command" {
			arg = "-c"
		}
		if !strings.HasPrefix(arg, "-") || len(arg) < 2 {
			return false
		}
		flags := arg[1:]
		for j, flag := range flags {
			if flag == 'c' && j == len(flags)-1 {
				i++
				if i >= len(args) || !readOnlySQL(args[i]) {
					return false
				}
				queries++
			} else if !strings.ContainsRune("tAXq", flag) {
				return false
			}
		}
	}
	return queries > 0
}
