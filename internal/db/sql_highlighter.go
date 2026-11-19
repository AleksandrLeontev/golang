package db

import (
	"bytes"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// sqlHighlighter раскрашивает SQL-запросы ANSI-цветами для терминала.
// Самописной подсветки в проекте нет: это тонкая обёртка над
// alecthomas/chroma — стандартной библиотекой подсветки синтаксиса
// в Go (её используют Hugo, GitLab и другие).
type sqlHighlighter struct {
	lexer     chroma.Lexer
	formatter chroma.Formatter
	style     *chroma.Style
}

func newSQLHighlighter() *sqlHighlighter {
	return &sqlHighlighter{
		lexer:     lexers.Get("sql"),
		formatter: formatters.Get("terminal256"),
		style:     styles.Get("dracula"),
	}
}

// highlight возвращает query, обёрнутый в ANSI-коды. При любой ошибке
// парсинга возвращает исходный текст: лог запроса должен попасть в
// вывод в любом случае.
func (highlighter *sqlHighlighter) highlight(query string) string {
	tokens, err := highlighter.lexer.Tokenise(nil, query)
	if err != nil {
		return query
	}
	var buffer bytes.Buffer
	if err := highlighter.formatter.Format(&buffer, highlighter.style, tokens); err != nil {
		return query
	}
	return strings.TrimRight(buffer.String(), "\n")
}
