package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/securepatrol/backend/internal/metrics"
	"github.com/securepatrol/backend/internal/push"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/settings"
)

// Push delivery channels. Unlike e-mail and WhatsApp they are not in the
// rule registry (Channels): nobody types a recipient, users subscribe their
// browsers and tablets register an FCM token.

// pushRoute routes a push transport: counted in sp_push_sent_total, best
// effort. Push reads no channel settings.
func pushRoute(send func(context.Context, *repository.Delivery) error) route {
	return route{counter: metrics.PushSent, bestEffort: true,
		send: func(ctx context.Context, _ settings.Channels, d *repository.Delivery) error { return send(ctx, d) }}
}

// pushDisabled is the sender of a push transport that is not configured.
func pushDisabled(_ context.Context, d *repository.Delivery) error {
	return fmt.Errorf("%w: %s", push.ErrDisabled, d.Channel)
}

// webPushChannel sends a staged browser push. The recipient is the
// subscription ID, the body the JSON payload.
type webPushChannel struct {
	web *push.WebPush
	db  repository.DBTX
}

func (c webPushChannel) send(ctx context.Context, d *repository.Delivery) error {
	sub, err := repository.GetPushSubscription(ctx, c.db, d.Recipient)
	if errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("%w: subscription was removed", push.ErrGone)
	}
	if err != nil {
		return err
	}
	return SendWebPush(ctx, c.db, c.web, sub.ID, push.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}, []byte(d.Body))
}

// SendWebPush sends one payload to a subscription and keeps its bookkeeping:
// success/failure stamps, and removal when the push service says it is gone.
func SendWebPush(ctx context.Context, db repository.DBTX, web *push.WebPush, id string, sub push.Subscription, payload []byte) error {
	var p push.WebPayload
	_ = json.Unmarshal(payload, &p)
	err := web.Send(ctx, sub, payload, push.WebOptionsFor(p))
	switch {
	case err == nil:
		if merr := repository.MarkPushSubscription(ctx, db, id, nil); merr != nil {
			return nil // sent; bookkeeping is best effort
		}
	case errors.Is(err, push.ErrGone):
		_ = repository.DeletePushSubscription(ctx, db, id)
	default:
		msg := truncate(err.Error(), 300)
		_ = repository.MarkPushSubscription(ctx, db, id, &msg)
	}
	return err
}

// fcmChannel sends a staged tablet data message. The recipient is the FCM
// token, the body the JSON TabletMessage.
type fcmChannel struct {
	fcm *push.FCM
	db  repository.DBTX
}

func (c fcmChannel) send(ctx context.Context, d *repository.Delivery) error {
	var m push.TabletMessage
	if err := json.Unmarshal([]byte(d.Body), &m); err != nil {
		return fmt.Errorf("%w: invalid tablet message", push.ErrGone)
	}
	err := c.fcm.Send(ctx, d.Recipient, m)
	if errors.Is(err, push.ErrGone) {
		_ = repository.ClearPushToken(ctx, c.db, d.Recipient)
	}
	return err
}

// UsePush routes the push channels to their transports. A disabled transport
// keeps its default route, whose queued rows fail with push.ErrDisabled.
func (w *Worker) UsePush(s *push.Service) {
	if s.WebEnabled() {
		w.channels[repository.ChannelWebPush] = pushRoute(webPushChannel{web: s.Web, db: w.db}.send)
	}
	if s.FCMEnabled() {
		w.channels[repository.ChannelFCM] = pushRoute(fcmChannel{fcm: s.FCM, db: w.db}.send)
	}
}
