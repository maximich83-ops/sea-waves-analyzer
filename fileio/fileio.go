// Package fileio містить файлові операції утиліти: читання набору з диска
// та створення нових вихідних файлів без заміни наявних.
package fileio

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/maximich83-ops/sea-waves-analyzer/dataset"
)

// ReadDataset відкриває файл набору й декодує його з обмеженням розміру.
// Каталог замість файла, відсутній файл чи помилка читання повертаються як помилка.
func ReadDataset(path string) (dataset.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return dataset.File{}, fmt.Errorf("відкриття %q: %w", path, err)
	}
	data, readErr := dataset.Decode(f)
	if err := errors.Join(readErr, f.Close()); err != nil {
		return dataset.File{}, fmt.Errorf("набір %q: %w", path, err)
	}
	return data, nil
}

// WriteNew створює новий файл і записує в нього content.
// Наявний файл не відкривається для запису (os.O_EXCL), відсутні батьківські
// каталоги не створюються. Якщо запис або закриття не вдалися, створений
// цим викликом неповний файл видаляється; помилка видалення також повертається.
// Це не атомарна транзакція й не захист від вимкнення живлення.
func WriteNew(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("створення %q: %w", path, err)
	}
	n, writeErr := f.Write(content)
	if writeErr == nil && n != len(content) {
		writeErr = io.ErrShortWrite
	}
	if err := errors.Join(writeErr, f.Close()); err != nil {
		if rmErr := os.Remove(path); rmErr != nil {
			return fmt.Errorf("запис %q: %w; неповний файл не вдалося видалити: %v", path, err, rmErr)
		}
		return fmt.Errorf("запис %q: %w (неповний файл видалено)", path, err)
	}
	return nil
}
