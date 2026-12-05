package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Click is a single recorded visit to a link. Country and region are
// populated by the caller from a GeoIP lookup and empty when no location is
// available.
type Click struct {
	ID        int64
	LinkID    int64
	Timestamp time.Time
	IP        string
	UserAgent string
	Referrer  string
	Country   string
	Region    string
}

// RecordClick inserts a click and increments the parent link's
// click_count in one transaction. The redirect handler filters known bots
// before calling RecordClick. Country and region come from a GeoIP lookup
// the caller already performed on the client IP; pass "" when no location
// was found.
func RecordClick(ctx context.Context, sqlDB Handle, linkID int64, rawIP, userAgent, referrer, country, region string) (*Click, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var click *Click
	err := WithTransaction(ctx, sqlDB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO clicks (link_id, ip, user_agent, referrer, country, region) VALUES (?, ?, ?, ?, ?, ?)`,
			linkID, nullableString(rawIP), nullableString(userAgent), nullableString(referrer), nullableString(country), nullableString(region))
		if err != nil {
			return HandleQueryError(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("db: record click: %w", err)
		}

		if _, err := tx.ExecContext(ctx, `UPDATE links SET click_count = click_count + 1 WHERE id = ?`, linkID); err != nil {
			return HandleQueryError(err)
		}

		row := tx.QueryRowContext(ctx,
			`SELECT id, link_id, timestamp, ip, user_agent, referrer, country, region
			 FROM clicks WHERE id = ?`, id)
		click, err = scanClick(row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return click, nil
}

// ClicksForLink returns clicks for linkID, most recent first, up to
// limit rows. Used by the per-link analytics page (IDEA.md "Endpoints":
// "Get link click statistics").
func ClicksForLink(ctx context.Context, sqlDB Handle, linkID int64, limit int) (out []Click, resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	rows, err := sqlDB.QueryContext(ctx,
		`SELECT id, link_id, timestamp, ip, user_agent, referrer, country, region
		 FROM clicks WHERE link_id = ? ORDER BY timestamp DESC LIMIT ?`, linkID, limit)
	if err != nil {
		return nil, HandleQueryError(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("db: close click rows: %w", err))
		}
	}()

	for rows.Next() {
		var c Click
		var ts int64
		var ip, ua, ref, country, region sql.NullString
		if err := rows.Scan(&c.ID, &c.LinkID, &ts, &ip, &ua, &ref, &country, &region); err != nil {
			return nil, fmt.Errorf("db: scan click: %w", err)
		}
		c.Timestamp = time.Unix(ts, 0).UTC()
		c.IP = ip.String
		c.UserAgent = ua.String
		c.Referrer = ref.String
		c.Country = country.String
		c.Region = region.String
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: iterate clicks: %w", err)
	}
	return out, nil
}

func scanClick(row *sql.Row) (*Click, error) {
	var c Click
	var ts int64
	var ip, ua, ref, country, region sql.NullString
	if err := row.Scan(&c.ID, &c.LinkID, &ts, &ip, &ua, &ref, &country, &region); err != nil {
		return nil, HandleQueryError(err)
	}
	c.Timestamp = time.Unix(ts, 0).UTC()
	c.IP = ip.String
	c.UserAgent = ua.String
	c.Referrer = ref.String
	c.Country = country.String
	c.Region = region.String
	return &c, nil
}

func nullableString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
