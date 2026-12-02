package migrations

import (
	"errors"
	"strings"
)

func splitStatements(script string) ([]string, error) {
	var statements []string
	start := 0
	blockCommentDepth := 0
	lineComment := false
	singleQuoted := false
	doubleQuoted := false
	dollarQuote := ""

	for i := 0; i < len(script); {
		switch {
		case lineComment:
			if script[i] == '\n' {
				lineComment = false
			}
			i++
		case blockCommentDepth > 0:
			switch {
			case strings.HasPrefix(script[i:], "/*"):
				blockCommentDepth++
				i += 2
			case strings.HasPrefix(script[i:], "*/"):
				blockCommentDepth--
				i += 2
			default:
				i++
			}
		case dollarQuote != "":
			if strings.HasPrefix(script[i:], dollarQuote) {
				i += len(dollarQuote)
				dollarQuote = ""
			} else {
				i++
			}
		case singleQuoted:
			switch {
			case script[i] == '\\' && i+1 < len(script):
				i += 2
			case script[i] == '\'' && i+1 < len(script) && script[i+1] == '\'':
				i += 2
			case script[i] == '\'':
				singleQuoted = false
				i++
			default:
				i++
			}
		case doubleQuoted:
			if script[i] == '"' && i+1 < len(script) && script[i+1] == '"' {
				i += 2
			} else if script[i] == '"' {
				doubleQuoted = false
				i++
			} else {
				i++
			}
		default:
			switch {
			case strings.HasPrefix(script[i:], "--"):
				lineComment = true
				i += 2
			case strings.HasPrefix(script[i:], "/*"):
				blockCommentDepth = 1
				i += 2
			case script[i] == '\'':
				singleQuoted = true
				i++
			case script[i] == '"':
				doubleQuoted = true
				i++
			case script[i] == '$':
				if delimiter := dollarQuoteAt(script, i); delimiter != "" {
					dollarQuote = delimiter
					i += len(delimiter)
				} else {
					i++
				}
			case script[i] == ';':
				if statement := strings.TrimSpace(script[start:i]); statement != "" {
					statements = append(statements, statement)
				}
				i++
				start = i
			default:
				i++
			}
		}
	}

	if blockCommentDepth != 0 || singleQuoted || doubleQuoted || dollarQuote != "" {
		return nil, errors.New("unterminated SQL quote or block comment")
	}
	if statement := strings.TrimSpace(script[start:]); statement != "" {
		statements = append(statements, statement)
	}
	return statements, nil
}

func dollarQuoteAt(script string, start int) string {
	if start+1 >= len(script) {
		return ""
	}
	end := strings.IndexByte(script[start+1:], '$')
	if end < 0 {
		return ""
	}
	tag := script[start+1 : start+1+end]
	for index, char := range tag {
		valid := char == '_' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z'
		if index > 0 {
			valid = valid || char >= '0' && char <= '9'
		}
		if !valid {
			return ""
		}
	}
	return script[start : start+end+2]
}
