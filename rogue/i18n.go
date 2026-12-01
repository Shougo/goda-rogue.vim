package rogue

import (
	"embed"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The messages in other languages than Japanese (Shougo 2026-12-01: the
// messages only; the names of items, monsters and seals stay as they
// are). The Japanese text is the key, as gettext's: lang/<language>.txt
// has its translations, a line each, the Japanese and the translation
// separated by a tab (\t and \n written so in them). A message without a
// translation stays Japanese, so the translations can come a little at a
// time. A message made of parts is said with sayf, its format the key:
// the translation may change the order of its arguments (%[2]s).

//go:embed lang
var langFS embed.FS

// Language is the language of the messages: "" (Japanese) or the name of
// a file of lang, "en". Vim sets it (g:goda_rogue#language).
var Language string

// catalogs are the translations read, by language.
var catalogs sync.Map

// catalog returns the translations of the language lang (nil for
// Japanese, or one that has none).
func catalog(lang string) map[string]string {
	if lang == "" || lang == "ja" {
		return nil
	}
	if c, ok := catalogs.Load(lang); ok {
		return c.(map[string]string)
	}
	c := map[string]string{}
	if b, err := langFS.ReadFile("lang/" + lang + ".txt"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			ja, tr, ok := strings.Cut(line, "\t")
			if !ok || strings.HasPrefix(line, "#") || tr == "" {
				continue
			}
			c[UnescapeCatalog(ja)] = UnescapeCatalog(tr)
		}
	}
	catalogs.Store(lang, c)
	return c
}

// UnescapeCatalog reads \t, \n and \s (a space, kept at the end of a
// line, where an editor may take it away) of a line of a catalog
// (lang/*.txt). cmd/i18n reads the catalogs by it too: they take a text
// the same.
func UnescapeCatalog(s string) string {
	return strings.NewReplacer(`\t`, "\t", `\n`, "\n", `\s`, " ", `\\`, `\`).Replace(s)
}

// tr returns the text s (Japanese) in the language of the messages.
func tr(s string) string {
	if t, ok := catalog(Language)[s]; ok {
		return t
	}
	return s
}

// sayf says the message of the format (Japanese, the key), with args.
// The arguments that are strings are translated too: a word of a table
// (phrase), a state; a name, which has no translation, stays.
func (g *Game) sayf(format string, args ...any) {
	g.say(trf(format, args...))
}

// trf is the text of the format (Japanese, the key) with args, in the
// language of the messages; the arguments that are strings are translated
// too.
func trf(format string, args ...any) string {
	args = slices.Clone(args)
	for i, a := range args {
		if s, ok := a.(string); ok {
			args[i] = tr(s)
		}
	}
	return fmt.Sprintf(tr(format), args...)
}

// capitalize is s with its first letter upper-case, if it is an ASCII
// one (a text in English made of a part that starts lower-case: why the
// run is over); Japanese stays as it is.
func capitalize(s string) string {
	if s != "" && s[0] >= 'a' && s[0] <= 'z' {
		return string(s[0]-'a'+'A') + s[1:]
	}
	return s
}

// phrase marks s, a text of a table, as one to translate: it is s, which
// is translated when it is said (say, sayf, tr), in the language of then.
// cmd/i18n finds it.
func phrase(s string) string { return s }
