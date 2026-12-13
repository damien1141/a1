package notify

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

type fakeNotifier struct {
	sent []string
	err  error
}

func (f *fakeNotifier) SendNotification(_ context.Context, content string) error {
	f.sent = append(f.sent, content)
	return f.err
}

func TestDefaultRegistry(t *testing.T) {
	assert.Nil(t, Default(), "no notifier before registration")
	f := &fakeNotifier{}
	SetDefault(f)
	assert.Same(t, f, Default())
	SetDefault(nil)
	assert.Nil(t, Default())
}

func TestNotifyBestEffort(t *testing.T) {
	ctx := context.Background()
	assert.False(t, Notify(ctx, "hello"), "no notifier: no failure, just no send")

	f := &fakeNotifier{}
	SetDefault(f)
	assert.True(t, Notify(ctx, "job done"), "with a notifier: best-effort send")
	assert.Equal(t, []string{"job done"}, f.sent)
	SetDefault(nil)
}
