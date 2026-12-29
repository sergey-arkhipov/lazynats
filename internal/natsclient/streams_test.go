package natsclient // замените на имя своего пакета

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateStream(t *testing.T) {
	const name = "Test-Stream"

	tests := []struct {
		name     string
		subjects []string
		wantErr  bool
	}{
		{name: "success", subjects: []string{"custom.good.subj"}},
		{name: "bad subject", subjects: []string{"bad subj"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := setupTestClient(t)
			// стрима может и не быть, поэтому ошибку игнорируем
			t.Cleanup(func() { _ = c.DeleteStream(context.Background(), name) })

			err := c.CreateStream(t.Context(), name, tt.subjects)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestDeleteStream(t *testing.T) {
	const name = "Test-Stream"

	tests := []struct {
		name    string
		exists  bool // создать стрим перед удалением
		wantErr bool
	}{
		{name: "success", exists: true},
		{name: "not found", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := setupTestClient(t)
			ctx := t.Context()

			if tt.exists {
				err := c.CreateStream(ctx, name, []string{"custom.good.subj"})
				require.NoError(t, err, "prepare stream")
			}

			err := c.DeleteStream(ctx, name)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
