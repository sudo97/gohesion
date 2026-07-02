package frontend

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type Registry struct {
	byLanguage    map[string]Frontend
	languageByExt map[string]string
}

func NewRegistry() *Registry {
	return &Registry{
		byLanguage:    map[string]Frontend{},
		languageByExt: map[string]string{},
	}
}

func (r *Registry) Register(f Frontend) error {
	if f == nil {
		return fmt.Errorf("frontend is nil")
	}

	languageID := normalizeLanguageID(f.LanguageID())
	if languageID == "" {
		return fmt.Errorf("frontend language id is empty")
	}
	if _, exists := r.byLanguage[languageID]; exists {
		return fmt.Errorf("frontend already registered for language %q", languageID)
	}

	extensions := f.Extensions()
	if len(extensions) == 0 {
		return fmt.Errorf("frontend %q has no extensions", languageID)
	}

	for _, ext := range extensions {
		normalized := normalizeExtension(ext)
		if normalized == "" {
			return fmt.Errorf("frontend %q has invalid extension %q", languageID, ext)
		}
		if owner, exists := r.languageByExt[normalized]; exists {
			return fmt.Errorf("extension %q already registered by %q", normalized, owner)
		}
		r.languageByExt[normalized] = languageID
	}

	r.byLanguage[languageID] = f
	return nil
}

func (r *Registry) ByLanguage(languageID string) (Frontend, bool) {
	frontend, ok := r.byLanguage[normalizeLanguageID(languageID)]
	return frontend, ok
}

func (r *Registry) ByPath(path string) (Frontend, bool) {
	ext := normalizeExtension(filepath.Ext(path))
	if ext == "" {
		return nil, false
	}

	languageID, ok := r.languageByExt[ext]
	if !ok {
		return nil, false
	}

	frontend, exists := r.byLanguage[languageID]
	return frontend, exists
}

func (r *Registry) SupportedLanguages() []string {
	languages := make([]string, 0, len(r.byLanguage))
	for languageID := range r.byLanguage {
		languages = append(languages, languageID)
	}
	sort.Strings(languages)
	return languages
}

func normalizeLanguageID(languageID string) string {
	return strings.ToLower(strings.TrimSpace(languageID))
}

func normalizeExtension(ext string) string {
	ext = strings.TrimSpace(ext)
	if ext == "" {
		return ""
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return strings.ToLower(ext)
}
