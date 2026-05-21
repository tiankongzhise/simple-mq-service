package tenant

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const MaxQueueNameLength = 28

var (
	ErrInvalidName = errors.New("名称只能包含字母、数字、下划线和中划线，长度为 1 到 28")
	namePattern    = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,28}$`)
)

func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return ErrInvalidName
	}
	return nil
}

func PGMQName(tenantID, queueName string) (string, error) {
	if err := ValidateName(queueName); err != nil {
		return "", err
	}
	sum := sha1.Sum([]byte(tenantID))
	shortID := hex.EncodeToString(sum[:])[:12]
	pgmqName := fmt.Sprintf("t%s__%s", shortID, strings.ToLower(queueName))
	if len(pgmqName) > 47 {
		return "", ErrInvalidName
	}
	return pgmqName, nil
}
