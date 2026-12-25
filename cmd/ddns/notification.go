package main

import (
	"github.com/favonia/cloudflare-ddns/internal/notifier"
	"github.com/favonia/cloudflare-ddns/internal/updater"
)

func startupFailureNotification() notifier.Notification {
	return notifier.NewNotificationf(notifier.KindStartupFailure,
		"Cloudflare DDNS was misconfigured and could not start. Please check the logs for details.")
}

func startupNotification() notifier.Notification {
	return notifier.NewNotificationf(notifier.KindStartup, "Cloudflare DDNS has started.")
}

// schedulingFailureNotification adds the given schedule to the message.
// The schedule is the original UPDATE_CRON string.
func schedulingFailureNotification(schedule string) notifier.Notification {
	return notifier.NewNotificationf(notifier.KindSchedulingFailure,
		"Cloudflare DDNS stopped because no updates are scheduled in the near future. "+
			"Consider changing the value of UPDATE_CRON (%s).",
		schedule)
}

func shutdownNotification() notifier.Notification {
	return notifier.NewNotificationf(notifier.KindShutdown, "Cloudflare DDNS has stopped.")
}

// recoveryTracker remembers across scheduled update rounds whether a failure was
// reported since the last successful round. The zero value means no such failure.
type recoveryTracker struct {
	failureReported bool
}

// notification returns the notification for one update round. The first successful
// round after a reported failure yields a recovery notification, even if nothing
// was changed. Other rounds keep their own, possibly empty, notifications.
func (r *recoveryTracker) notification(msg updater.Message) notifier.Notification {
	notification := msg.Notification()

	if msg.Failed() {
		// A failure without a notification was never reported, so it does not
		// need a recovery notification by itself.
		r.failureReported = r.failureReported || !notification.IsEmpty()
		return notification
	}

	if !r.failureReported {
		return notification
	}

	r.failureReported = false
	return notifier.NewNotification(notifier.KindRecovery, notifier.MergeMessages(
		notifier.NewMessagef("Cloudflare DDNS is working again after an earlier failure."),
		notification.Message,
	))
}
