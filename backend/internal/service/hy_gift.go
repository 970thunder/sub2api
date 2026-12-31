package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"time"
)

// NewYearOpening is the worker wake-up time. PostgreSQL enforces the exact eligibility window.
func NewYearOpening() time.Time {
	return time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
}

func (s *RedeemService) ClaimNewYear(ctx context.Context, uid int64, code string) (int, error) {
	hash := sha256.Sum256([]byte(code))
	rows, err := s.entClient.QueryContext(ctx, "SELECT hy_claim_gift($1,$2)", uid, hash[:])
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var pos int
	if rows.Next() {
		err = rows.Scan(&pos)
	}
	if e := rows.Close(); e != nil {
		return 0, e
	}
	if err == nil && pos > 0 && pos <= 5 {
		if s.billingCacheService != nil {
			_ = s.billingCacheService.InvalidateUserBalance(ctx, uid)
		}
		if s.authCacheInvalidator != nil {
			s.authCacheInvalidator.InvalidateAuthCacheByUserID(ctx, uid)
		}
	}
	return pos, err
}

func (s *EmailService) SendGift(ctx context.Context, to, subject, plain, html string) error {
	cfg, e := s.GetSMTPConfig(ctx)
	if e != nil {
		return e
	}
	msg, e := buildSMTPMessage(cfg, to, subject, "")
	if e != nil {
		return e
	}
	header, _, ok := bytes.Cut(msg.data, []byte("\r\nContent-Type:"))
	if !ok {
		return errors.New("invalid message header")
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	buf.Write(header)
	buf.WriteString("\r\nContent-Type: multipart/alternative; boundary=\"" + writer.Boundary() + "\"\r\n\r\n")
	for i, body := range []string{plain, html} {
		part, e := writer.CreatePart(textproto.MIMEHeader{"Content-Type": {[]string{"text/plain", "text/html"}[i] + "; charset=UTF-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if e != nil {
			return e
		}
		qp := quotedprintable.NewWriter(part)
		if _, e = qp.Write([]byte(body)); e != nil {
			return e
		}
		if e = qp.Close(); e != nil {
			return e
		}
	}
	if e = writer.Close(); e != nil {
		return e
	}
	msg.data = buf.Bytes()
	return s.sendComposed(cfg, msg)
}
