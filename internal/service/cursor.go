package service

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/hackfeed/taskmaster/internal/domain"
)

const cursorFingerprintBytes = 4

func EncodeCursor(filter domain.TaskFilter, lastID int64) string {
	payload := strconv.FormatInt(lastID, 10) + "." + filterFingerprint(filter)
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func DecodeCursor(filter domain.TaskFilter, cursor string) (int64, error) {
	invalid := domain.Invalid("cursor", "is not a valid cursor")

	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, invalid
	}
	rawID, fingerprint, ok := strings.Cut(string(decoded), ".")
	if !ok {
		return 0, invalid
	}
	if fingerprint != filterFingerprint(filter) {
		return 0, domain.Invalid("cursor", "was issued for a different team or filter")
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalid
	}
	return id, nil
}

func filterFingerprint(filter domain.TaskFilter) string {
	status := ""
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	assignee := ""
	if filter.AssigneeID != nil {
		assignee = strconv.FormatInt(*filter.AssigneeID, 10)
	}

	sum := sha256.Sum256(fmt.Appendf(nil, "team=%d;status=%s;assignee=%s",
		filter.TeamID, status, assignee))
	return hex.EncodeToString(sum[:cursorFingerprintBytes])
}
