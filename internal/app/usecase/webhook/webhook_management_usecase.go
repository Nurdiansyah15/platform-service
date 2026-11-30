package webhook

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	auditconstant "platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/webhook/constant"
	"platform-service/internal/domain/webhook/entity"
	"platform-service/internal/domain/webhook/service"
	"platform-service/internal/domain/webhook/valueobject"
)

// EventTypes menampilkan katalog event yang dapat dilanggan webhook.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *WebhookUseCase) EventTypes() []dto.EventTypeResponse {
	out := make([]dto.EventTypeResponse, 0, len(constant.EventTypes))
	for _, t := range constant.EventTypes {
		out = append(out, dto.EventTypeResponse{Type: t, Emitted: !constant.NotEmittedEventTypes[t]})
	}
	return out
}

// List menampilkan webhook solution (tanpa secret).
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) List(ctx context.Context, solutionID string, q dto.ListWebhookQuery) ([]dto.WebhookResponse, dto.Meta, error) {
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return nil, dto.Meta{}, mapWebhookDomainError(err)
	}
	items, meta, err := uc.deps.Query.List(ctx, port.WebhookListReadQuery{SolutionID: solutionID, Status: q.Status, PaginationParams: q.PaginationParams})
	if err != nil {
		return nil, dto.Meta{}, mapWebhookDomainError(err)
	}
	return items, meta, nil
}

// Get menampilkan satu webhook (tanpa secret).
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) Get(ctx context.Context, webhookID string) (*dto.WebhookResponse, error) {
	e, err := uc.deps.Endpoints.FindByID(ctx, webhookID)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	resp := toWebhookResponse(e)
	return &resp, nil
}

// Update mengubah URL, jenis event, atau status webhook.
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) Update(ctx context.Context, webhookID string, req dto.UpdateWebhookRequest) (*dto.WebhookResponse, error) {
	var (
		newURL     *string
		eventTypes []string
		status     *valueobject.EndpointStatus
	)
	if req.URL != nil {
		v, err := valueobject.NewEndpointURL(*req.URL, uc.deps.AllowInsecureURL)
		if err != nil {
			return nil, mapWebhookDomainError(err)
		}
		newURL = &v
	}
	if req.EventTypes != nil {
		var err error
		if eventTypes, err = valueobject.NewEventTypes(*req.EventTypes); err != nil {
			return nil, mapWebhookDomainError(err)
		}
	}
	if req.Status != nil {
		st := valueobject.EndpointStatus(*req.Status)
		status = &st
	}
	var resp dto.WebhookResponse
	err := uc.change(ctx, webhookID, func(e *entity.Endpoint) (string, bool, error) {
		changed := e.Update(newURL, eventTypes, status, uc.now())
		return auditconstant.ActionWebhookEndpointUpdated, changed, nil
	}, &resp)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	return &resp, nil
}

// RotateSecret membuat secret baru; yang lama langsung tidak dipakai. Pengiriman yang ditolak
// penerima selama pergantian dicoba ulang dengan secret baru.
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) RotateSecret(ctx context.Context, webhookID string) (*dto.WebhookWithSecretResponse, error) {
	secret, err := newSecret()
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	encrypted, err := uc.deps.Cipher.Encrypt(secret)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	var resp dto.WebhookResponse
	err = uc.change(ctx, webhookID, func(e *entity.Endpoint) (string, bool, error) {
		e.RotateSecret(encrypted, uc.now())
		return auditconstant.ActionWebhookSecretRotated, true, nil
	}, &resp)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	return &dto.WebhookWithSecretResponse{WebhookResponse: resp, Secret: secret}, nil
}

// Delete menghapus webhook (soft delete); pengiriman yang tersisa tidak dikirim lagi.
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) Delete(ctx context.Context, webhookID string) error {
	err := uc.change(ctx, webhookID, func(e *entity.Endpoint) (string, bool, error) {
		e.Delete(uc.now())
		return auditconstant.ActionWebhookEndpointDeleted, true, nil
	}, nil)
	if err != nil {
		return mapWebhookDomainError(err)
	}
	return nil
}

// Test mengirim event webhook.test bertanda tangan langsung ke endpoint (juga saat dimatikan) dan
// melaporkan hasilnya. Tidak masuk riwayat pengiriman.
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) Test(ctx context.Context, webhookID string) (*dto.WebhookTestResponse, error) {
	e, err := uc.deps.Endpoints.FindByID(ctx, webhookID)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	secret, err := uc.deps.Cipher.Decrypt(e.SecretEncrypted)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	now := uc.now()
	data, err := json.Marshal(map[string]string{"webhook_id": e.ID})
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	item := toEventItem(uuid.NewString(), constant.EventTypeTest, nil, &e.SolutionID, now, data)
	req, err := signedRequest(e.URL, secret, item, now)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	code, sendErr := uc.deps.Sender.Send(ctx, req)
	out := (&entity.Delivery{}).Evaluate(code, sendErr, now)
	return &dto.WebhookTestResponse{
		Success: out.Status == valueobject.DeliverySuccess, StatusCode: out.ResponseCode, Error: out.Error,
		DurationMS: uc.now().Sub(now).Milliseconds(),
	}, nil
}

// ListDeliveries menampilkan riwayat pengiriman webhook, terbaru lebih dulu. Isi event tidak disertakan.
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) ListDeliveries(ctx context.Context, webhookID string, q dto.ListWebhookDeliveryQuery) ([]dto.WebhookDeliveryResponse, dto.Meta, error) {
	if _, err := uc.deps.Endpoints.FindByID(ctx, webhookID); err != nil {
		return nil, dto.Meta{}, mapWebhookDomainError(err)
	}
	items, meta, err := uc.deps.Query.ListDeliveries(ctx, port.WebhookDeliveryListReadQuery{
		WebhookID: webhookID, Status: q.Status, EventType: q.EventType, PaginationParams: q.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapWebhookDomainError(err)
	}
	return items, meta, nil
}

// RetryDelivery menjadwalkan ulang pengiriman sekarang dengan jatah percobaan baru. Pengiriman yang
// sudah sukses boleh diulang; yang masih antre, atau endpoint-nya mati, ditolak.
//
// Required — auth: user (platform admin) | scope: -
func (uc *WebhookUseCase) RetryDelivery(ctx context.Context, deliveryID string) (*dto.WebhookDeliveryResponse, error) {
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		d, err := uc.deps.Deliveries.FindForUpdate(ctx, deliveryID)
		if err != nil {
			return err
		}
		e, err := uc.deps.Endpoints.FindByID(ctx, d.EndpointID)
		if err != nil {
			if isDomainCode(err, constant.CodeWebhookNotFound) {
				err = domainerr.New(constant.CodeDeliveryNotFound)
			}
			return err
		}
		if e.Status != valueobject.EndpointActive {
			return domainerr.New(constant.CodeWebhookDisabled)
		}
		if d.Status == valueobject.DeliveryPending {
			return domainerr.New(constant.CodeDeliveryPending)
		}
		if err := uc.deps.Deliveries.Requeue(ctx, d.ID, uc.now()); err != nil {
			return err
		}
		return uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: auditconstant.ActionWebhookDeliveryRetried, SolutionID: &e.SolutionID,
			TargetType: auditconstant.TargetWebhookEndpoint, TargetID: e.ID,
			Metadata: map[string]any{"delivery_id": d.ID, "event_id": d.EventID},
		})
	})
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	resp, err := uc.deps.Query.FindDelivery(ctx, deliveryID)
	if err != nil {
		return nil, mapWebhookDomainError(err)
	}
	return resp, nil
}

// change mengubah endpoint dengan kunci baris beserta catatan auditnya.
func (uc *WebhookUseCase) change(ctx context.Context, id string, apply func(e *entity.Endpoint) (action string, changed bool, err error), resp *dto.WebhookResponse) error {
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		e, err := uc.deps.Endpoints.FindByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}
		action, changed, err := apply(e)
		if err != nil {
			return err
		}
		if changed {
			if err := uc.deps.Endpoints.Save(ctx, e); err != nil {
				return err
			}
			if err := uc.deps.Audit.Record(ctx, endpointEntry(action, e)); err != nil {
				return err
			}
		}
		if resp != nil {
			*resp = toWebhookResponse(e)
		}
		return nil
	})
}

// endpointEntry hanya mencatat host: path / query URL webhook sering memuat token.
func endpointEntry(action string, e *entity.Endpoint) port.AuditEntry {
	host := ""
	if parsed, err := url.Parse(e.URL); err == nil {
		host = parsed.Host
	}
	return port.AuditEntry{
		Action: action, SolutionID: &e.SolutionID, TargetType: auditconstant.TargetWebhookEndpoint, TargetID: e.ID,
		Metadata: map[string]any{"host": host, "event_types": e.EventTypes, "status": string(e.Status)},
	}
}

// signedRequest menyusun pengiriman bertanda tangan; dipakai dispatcher dan kirim uji.
func signedRequest(endpointURL, secret string, item dto.EventItem, now time.Time) (port.WebhookRequest, error) {
	body, err := json.Marshal(item)
	if err != nil {
		return port.WebhookRequest{}, err
	}
	ts := now.Unix()
	return port.WebhookRequest{
		URL: endpointURL,
		Headers: map[string]string{
			"Content-Type":  "application/json",
			"User-Agent":    "platform-webhooks/1",
			HeaderEventID:   item.ID,
			HeaderEventType: item.Type,
			HeaderTimestamp: strconv.FormatInt(ts, 10),
			HeaderSignature: service.Sign(secret, ts, body),
		},
		Body: body,
	}, nil
}
