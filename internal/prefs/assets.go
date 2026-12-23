package prefs

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"unicode/utf8"
)

type Asset struct {
	Name, File string
	Thumbnail  string `json:",omitempty"`
}

func validateAssets(list []Asset) error {
	names := make(map[string]bool)
	for _, a := range list {
		key := strings.ToLower(strings.TrimSpace(a.Name))
		if key == "" || utf8.RuneCountInString(key) > 80 || strings.ContainsAny(a.Name, "\r\n\t") || a.File == "" || len(a.Thumbnail) > 32768 {
			return errors.New("素材名称需为 1 至 80 个字符")
		}
		if names[key] {
			return errors.New("素材名称已存在")
		}
		names[key] = true
	}
	return nil
}
func ReadAssets(path string) ([]Asset, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Asset
	if err = json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	return entries, validateAssets(entries)
}
func WriteAssets(path string, list []Asset) error {
	if err := validateAssets(list); err != nil {
		return err
	}
	if path == "" || writeJSON(path, list) != nil {
		return errors.New("素材库保存失败")
	}
	return nil
}
