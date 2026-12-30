package app

import (
	"testing"

	"github.com/k4wai1/wpa-tui/internal/backend/fake"
)

func TestQueueStartupNoticeAddsToastAndSchedulesClear(t *testing.T) {
	model := NewModel(fake.New())
	model.QueueStartupNotice(ToastSuccess, "Recovered from an interrupted operation.")
	if len(model.Toasts) != 1 || model.Toasts[0].Severity != ToastSuccess || model.Toasts[0].Sticky {
		t.Fatalf("toasts = %+v", model.Toasts)
	}
	if model.startupToastID == 0 || model.startupToastID != model.Toasts[0].ID {
		t.Fatalf("startupToastID = %d, toasts = %+v", model.startupToastID, model.Toasts)
	}
	if cmd := model.Init(); cmd == nil {
		t.Fatal("Init returned nil with a startup notice")
	}

	errorModel := NewModel(fake.New())
	errorModel.QueueStartupNotice(ToastError, "Recovery failed.")
	if len(errorModel.Toasts) != 1 || !errorModel.Toasts[0].Sticky || errorModel.startupToastID != 0 {
		t.Fatalf("error notice = %+v, startupToastID=%d", errorModel.Toasts, errorModel.startupToastID)
	}
	errorModel.QueueStartupNotice(ToastInfo, "")
	if len(errorModel.Toasts) != 1 {
		t.Fatalf("empty notice was added: %+v", errorModel.Toasts)
	}
}
