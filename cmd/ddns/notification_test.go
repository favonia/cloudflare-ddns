package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/favonia/cloudflare-ddns/internal/heartbeat"
	"github.com/favonia/cloudflare-ddns/internal/notifier"
	"github.com/favonia/cloudflare-ddns/internal/updater"
)

func TestLifecycleNotifications(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		build       func() notifier.Notification
		wantKind    notifier.Kind
		wantPayload string
	}{
		"startup failure": {
			startupFailureNotification,
			notifier.KindStartupFailure,
			"Cloudflare DDNS was misconfigured and could not start. Please check the logs for details.",
		},
		"startup": {
			startupNotification,
			notifier.KindStartup,
			"Cloudflare DDNS has started.",
		},
		"scheduling failure": {
			func() notifier.Notification { return schedulingFailureNotification("@every 5m") },
			notifier.KindSchedulingFailure,
			"Cloudflare DDNS stopped because no updates are scheduled in the near future. " +
				"Consider changing the value of UPDATE_CRON (@every 5m).",
		},
		"shutdown": {
			shutdownNotification,
			notifier.KindShutdown,
			"Cloudflare DDNS has stopped.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := tc.build()
			require.Equal(t, tc.wantKind, got.Kind)
			require.Equal(t, tc.wantPayload, got.Format())
		})
	}
}

func TestRecoveryTracker(t *testing.T) {
	t.Parallel()

	const recovered = "Cloudflare DDNS is working again after an earlier failure."

	newRound := func(ok bool, kind notifier.Kind, message notifier.Message) updater.Message {
		return updater.Message{
			HeartbeatMessage: heartbeat.Message{OK: ok, Lines: nil},
			NotifierMessage:  message,
			NotificationKind: kind,
		}
	}
	unchanged := newRound(true, notifier.KindUpdate, notifier.NewMessage())
	updated := newRound(true, notifier.KindUpdate, notifier.NewMessagef("Updated."))
	failed := newRound(false, notifier.KindUpdateFailure, notifier.NewMessagef("Failed."))
	failedSilently := newRound(false, notifier.KindUpdateFailure, notifier.NewMessage())

	type want struct {
		kind    notifier.Kind
		payload string
	}
	wantUnchanged := want{notifier.KindUpdate, ""}
	wantUpdated := want{notifier.KindUpdate, "Updated."}
	wantFailed := want{notifier.KindUpdateFailure, "Failed."}
	wantFailedSilently := want{notifier.KindUpdateFailure, ""}
	wantRecovered := want{notifier.KindRecovery, recovered}
	wantRecoveredAndUpdated := want{notifier.KindRecovery, recovered + " Updated."}

	for name, tc := range map[string]struct {
		rounds []updater.Message
		want   []want
	}{
		"no failure": {
			[]updater.Message{unchanged, updated, unchanged},
			[]want{wantUnchanged, wantUpdated, wantUnchanged},
		},
		"recovery without changes is reported once": {
			[]updater.Message{failed, unchanged, unchanged, updated},
			[]want{wantFailed, wantRecovered, wantUnchanged, wantUpdated},
		},
		"recovery with changes is one notification": {
			[]updater.Message{failed, updated, unchanged},
			[]want{wantFailed, wantRecoveredAndUpdated, wantUnchanged},
		},
		"consecutive failures": {
			[]updater.Message{failed, failed, unchanged, unchanged},
			[]want{wantFailed, wantFailed, wantRecovered, wantUnchanged},
		},
		"repeated recoveries": {
			[]updater.Message{failed, unchanged, failed, unchanged},
			[]want{wantFailed, wantRecovered, wantFailed, wantRecovered},
		},
		"unreported failure": {
			[]updater.Message{failedSilently, unchanged},
			[]want{wantFailedSilently, wantUnchanged},
		},
		"unreported failure keeps an earlier reported one": {
			[]updater.Message{failed, failedSilently, unchanged},
			[]want{wantFailed, wantFailedSilently, wantRecovered},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var recovery recoveryTracker
			for i, round := range tc.rounds {
				got := recovery.notification(round)
				require.Equal(t, tc.want[i].kind, got.Kind, "round %d", i)
				require.Equal(t, tc.want[i].payload, got.Format(), "round %d", i)
			}
		})
	}
}
