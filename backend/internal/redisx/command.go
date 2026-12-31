package redisx

import (
	"errors"
	"strings"
)

// ParseCommandLine 把一行 redis-cli 风格命令切分为参数，支持单引号、双引号与反斜杠转义。
func ParseCommandLine(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	hasToken := false
	inSingle, inDouble := false, false
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if inSingle {
			switch r {
			case '\'':
				inSingle = false
			case '\\':
				if i+1 < len(runes) {
					i++
					cur.WriteRune(unescapeRune(runes[i]))
				}
			default:
				cur.WriteRune(r)
			}
			continue
		}
		if inDouble {
			switch r {
			case '"':
				inDouble = false
			case '\\':
				if i+1 < len(runes) {
					i++
					cur.WriteRune(unescapeRune(runes[i]))
				}
			default:
				cur.WriteRune(r)
			}
			continue
		}
		switch {
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if hasToken {
				args = append(args, cur.String())
				cur.Reset()
				hasToken = false
			}
		case r == '\'':
			inSingle = true
			hasToken = true
		case r == '"':
			inDouble = true
			hasToken = true
		case r == '\\':
			hasToken = true
			if i+1 < len(runes) {
				i++
				cur.WriteRune(unescapeRune(runes[i]))
			}
		default:
			hasToken = true
			cur.WriteRune(r)
		}
	}
	if inSingle || inDouble {
		return nil, errors.New("引号未闭合")
	}
	if hasToken {
		args = append(args, cur.String())
	}
	if len(args) == 0 {
		return nil, errors.New("命令不能为空")
	}
	if len(args) > 500 {
		return nil, errors.New("命令参数过多")
	}
	return args, nil
}

func unescapeRune(r rune) rune {
	switch r {
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	case '\\':
		return '\\'
	case '"':
		return '"'
	case '\'':
		return '\''
	}
	return r
}

// FormatCommand 把参数数组还原为一行可读命令（用于历史记录与界面回显）。
func FormatCommand(args []string) string {
	parts := make([]string, 0, len(args))
	for _, a := range args {
		parts = append(parts, quoteArg(a))
	}
	return strings.Join(parts, " ")
}

func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	needQuote := false
	for _, r := range s {
		if r <= ' ' || r == '"' || r == '\'' || r == '\\' {
			needQuote = true
			break
		}
	}
	if !needQuote {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// ArgsToBytes 把字符串参数转为字节参数。
func ArgsToBytes(args []string) [][]byte {
	out := make([][]byte, len(args))
	for i, a := range args {
		out[i] = []byte(a)
	}
	return out
}
