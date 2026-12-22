package prefs

import (
	"encoding/json"
	"os"
)

// WindowStore preserves all MyGo fields, including the pixel bounds used
// when displays have different DPI. It shares the atomic settings writer.
type WindowStore[T any] struct{ Path string }

func (store WindowStore[T]) LoadWindowStates() (map[string]T, error) {
	b, err := os.ReadFile(store.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]T
	if err = json.Unmarshal(b, &states); err != nil {
		return nil, err
	}
	return states, nil
}

func (store WindowStore[T]) SaveWindowStates(m map[string]T) error {
	return writeJSON(store.Path, m)
}
