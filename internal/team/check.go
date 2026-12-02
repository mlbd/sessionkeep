package team

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"

	"filippo.io/age"

	"sessionkeep/internal/s3lite"
)

// CheckPrefix is where the connection check puts its test file. A shared project's name cannot
// start with a dot, so it never meets a project's bundles.
const CheckPrefix = "sessionkeep/v1/.check/"

const checkBody = "SessionKeep connection check. This file is removed straight away; if it is still here, it is safe to delete.\n"

// CheckStep is one thing the connection check tried.
type CheckStep struct {
	Step string `json:"step"` // address, list, write, read, remove
	OK   bool   `json:"ok"`
	Note string `json:"note,omitempty"`
}

// CheckResult says whether a bucket can be used with a pair of keys and, when it cannot, what
// most likely is wrong.
type CheckResult struct {
	OK       bool        `json:"ok"`
	Endpoint string      `json:"endpoint"`
	Bucket   string      `json:"bucket"`
	Steps    []CheckStep `json:"steps"`
	// When it failed: "storage_refused" (the service answered no) or "storage_unreachable".
	Code string `json:"code,omitempty"`
	// What most likely is wrong: address, network, tls, access_key, secret_key, clock, bucket,
	// permission, read_only, region, service, altered or other.
	Cause   string   `json:"cause,omitempty"`
	Summary string   `json:"summary,omitempty"`
	Reasons []string `json:"reasons,omitempty"`
	Detail  string   `json:"detail,omitempty"` // the service's own words
	Warning string   `json:"warning,omitempty"`
}

// Check lists the bucket, writes a small test file, reads it back and removes it. Nothing else in
// the bucket is touched. random names the test file.
func Check(ctx context.Context, c *s3lite.Client, random string) CheckResult {
	r := CheckResult{Endpoint: c.Endpoint, Bucket: c.Bucket}
	step := func(name string, err error) bool {
		if err == nil {
			r.Steps = append(r.Steps, CheckStep{Step: name, OK: true})
			return true
		}
		r.Steps = append(r.Steps, CheckStep{Step: name, OK: false, Note: err.Error()})
		r.explain(name, err)
		return false
	}
	if _, err := s3lite.CheckEndpoint(c.Endpoint); !step("address", err) {
		return r
	}
	if _, err := c.List(ctx, CheckPrefix); !step("list", err) {
		return r
	}
	key := CheckPrefix + random + ".txt"
	if err := c.Put(ctx, key, []byte(checkBody)); !step("write", err) {
		return r
	}
	got, err := c.Get(ctx, key, 1<<10)
	if err == nil && !bytes.Equal(got, []byte(checkBody)) {
		err = errAltered
	}
	readOK := step("read", err)
	if err := c.Delete(ctx, key); err != nil {
		r.Steps = append(r.Steps, CheckStep{Step: "remove", OK: false, Note: err.Error()})
		r.Warning = fmt.Sprintf("The test file %s could not be removed (%v). SessionKeep never needs to remove anything, so this does not stop it working; you can delete the file yourself.", key, err)
	} else {
		r.Steps = append(r.Steps, CheckStep{Step: "remove", OK: true})
	}
	r.OK = readOK
	return r
}

var errAltered = errors.New("the test file came back different from what was written")

// refused reports a connection turned away. Windows reports it with its own error number
// (WSAECONNREFUSED), which is not syscall.ECONNREFUSED, so its wording is matched too.
func refused(err error) bool {
	msg := strings.ToLower(err.Error())
	return errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(msg, "connection refused") || strings.Contains(msg, "actively refused")
}

// explain fills in what most likely went wrong at a step.
func (r *CheckResult) explain(step string, err error) {
	r.Code = "storage_unreachable"
	var se *s3lite.StatusError
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var unknownCA x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var netErr net.Error
	switch {
	case step == "address":
		r.Cause, r.Summary = "address", "The storage address is not in the right form."
		r.Reasons = []string{
			"It should look like https://<account ID>.r2.cloudflarestorage.com, starting with https://.",
			"Nothing may come after the host: remove a bucket name or a slash at the end.",
		}
		r.Detail = err.Error()
		return
	case errors.Is(err, errAltered):
		r.Code, r.Cause, r.Summary = "storage_refused", "altered", "The test file came back different from what was written."
		r.Reasons = []string{"A proxy or security program between this computer and the storage changes what passes through.", "The address points to a service that is not S3-compatible storage."}
		return
	case errors.As(err, &se):
		r.Code = "storage_refused"
		r.Detail = strings.TrimSpace(fmt.Sprintf("%d %s %s", se.Status, se.Code, se.Message))
		r.explainAnswer(step, se)
		return
	case errors.As(err, &dns):
		r.Cause, r.Summary = "address", "The storage address could not be found."
		r.Reasons = []string{
			"The address has a typo, most likely in the account ID: copy it again from Cloudflare.",
			"This computer is offline, or its network blocks the lookup.",
		}
	case errors.As(err, &cert), errors.As(err, &unknownCA), errors.As(err, &hostname):
		r.Cause, r.Summary = "tls", "The secure connection to the storage could not be verified."
		r.Reasons = []string{
			"A proxy, VPN or antivirus that inspects secure connections is in the way.",
			"The address belongs to another service than the storage.",
			"This computer's date and time are wrong.",
		}
	case refused(err):
		r.Cause, r.Summary = "network", "Nothing answered at the storage address."
		r.Reasons = []string{"The address is wrong.", "A firewall blocks the connection."}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		r.Cause, r.Summary = "network", "The storage did not answer in time."
		r.Reasons = []string{
			"This computer is offline or the connection is very slow.",
			"A firewall or proxy holds the connection back.",
			"The storage service is having trouble: try again in a few minutes.",
		}
	default:
		r.Cause, r.Summary = "network", "The storage could not be reached."
		r.Reasons = []string{"This computer is offline.", "A firewall or proxy blocks the connection.", "The address is wrong."}
	}
	r.Detail = err.Error()
}

// explainAnswer reads a refusal from the storage service. The codes are those of the S3 API;
// when a service gives none, the status decides.
func (r *CheckResult) explainAnswer(step string, se *s3lite.StatusError) {
	writing := step == "write" || step == "read"
	switch {
	case se.Code == "InvalidAccessKeyId":
		r.Cause, r.Summary = "access_key", "The storage does not recognise this Access Key ID."
		r.Reasons = []string{
			"The Access Key ID has a typo, a missing character or an extra space: copy it again.",
			"The API token was deleted in Cloudflare: create a new one.",
			"The key belongs to another Cloudflare account than the one in the storage address.",
		}
	case se.Code == "SignatureDoesNotMatch":
		r.Cause, r.Summary = "secret_key", "The Secret Access Key does not match the Access Key ID."
		r.Reasons = []string{
			"The Secret Access Key has a typo, a missing character or an extra space: copy it again.",
			"The two keys come from different API tokens.",
			"The token was rolled in Cloudflare, which gives it a new secret.",
		}
	case se.Code == "RequestTimeTooSkewed":
		r.Cause, r.Summary = "clock", "This computer's clock is too far from the storage's."
		r.Reasons = []string{"Set the date, time and time zone of this computer to update automatically, then try again."}
	case se.Code == "NoSuchBucket" || se.Status == 404 && step == "list":
		r.Cause, r.Summary = "bucket", "There is no bucket with this name at this address."
		r.Reasons = []string{
			"The bucket name has a typo; it must match Cloudflare's list exactly, in lower case.",
			"The bucket has not been created yet: create it in Cloudflare first.",
			"The bucket is in another Cloudflare account, or in the EU jurisdiction (its address then has .eu. in it).",
		}
	case se.Code == "AuthorizationHeaderMalformed" || se.Code == "InvalidRegionName":
		r.Cause, r.Summary = "region", "The storage expects another region."
		r.Reasons = []string{"For Cloudflare R2 the region is auto. For another service, use the region its documentation gives."}
	case (se.Status == 401 || se.Status == 403) && writing:
		r.Cause, r.Summary = "read_only", "The keys can read this bucket but not write to it."
		r.Reasons = []string{
			"The API token has read-only permission: give it Object Read & Write in Cloudflare, or create a new token with it.",
			"The token is limited to other buckets for writing.",
		}
	case se.Status == 401 || se.Status == 403:
		r.Cause, r.Summary = "permission", "The storage refused these keys for this bucket."
		r.Reasons = []string{
			"The API token is limited to other buckets: add this bucket to it in Cloudflare.",
			"The token lacks Object Read & Write permission.",
			"One of the keys has a typo: copy both again.",
		}
	case se.Status >= 500:
		r.Cause, r.Summary = "service", "The storage service had a problem of its own."
		r.Reasons = []string{"Try again in a few minutes. If it goes on, check the service's status page."}
	default:
		r.Cause, r.Summary = "other", fmt.Sprintf("The storage refused the %s step.", step)
		r.Reasons = []string{"Check the address, the bucket name and both keys.", "The storage's own answer is below."}
	}
}

// ---- Exporting and importing a storage ------------------------------------------------------

// ExportKind and ExportFormat name a storage export.
const (
	ExportKind   = "sessionkeep-storage"
	ExportFormat = 1
	// CodePrefix starts the one-line form of an export (a "setup code").
	CodePrefix = "sessionkeep-storage:v1:"
	// MaxExportBytes bounds an export read back in.
	MaxExportBytes = 16 << 10
)

// Export is a storage's address and bucket and, when chosen, its keys locked with a passphrase.
// The sender's name is not part of it: each person types their own.
type Export struct {
	Kind     string `json:"kind"`
	Format   int    `json:"format"`
	Endpoint string `json:"endpoint"`
	Bucket   string `json:"bucket"`
	Region   string `json:"region,omitempty"`
	Keys     string `json:"keys,omitempty"` // base64 of the key pair, encrypted with age (scrypt)
}

// Code is the export as one line to copy and paste.
func (e Export) Code() string {
	raw, _ := json.Marshal(e)
	return CodePrefix + base64.RawURLEncoding.EncodeToString(raw)
}

// ParseExport reads an export as a setup code or as the JSON file. It checks only the form; the
// caller checks the address and bucket name.
func ParseExport(text string) (Export, error) {
	var e Export
	text = strings.TrimSpace(text)
	if len(text) > MaxExportBytes {
		return e, fmt.Errorf("this is longer than any storage export")
	}
	raw := []byte(text)
	if rest, ok := strings.CutPrefix(text, CodePrefix); ok {
		var err error
		if raw, err = base64.RawURLEncoding.DecodeString(strings.TrimRight(rest, "=")); err != nil {
			return e, fmt.Errorf("the setup code is cut short or altered")
		}
	} else if !strings.HasPrefix(text, "{") {
		return e, fmt.Errorf("this is neither a setup code (it starts with %s) nor an exported file", CodePrefix)
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, fmt.Errorf("the export could not be read: %v", err)
	}
	if e.Kind != ExportKind {
		return e, fmt.Errorf("this is not a SessionKeep storage export")
	}
	if e.Format != ExportFormat {
		return e, fmt.Errorf("this export is format %d; this version of SessionKeep reads format %d", e.Format, ExportFormat)
	}
	return e, nil
}

// LockKeys encrypts a key pair with a passphrase, the way bundles are.
func LockKeys(keys Secrets, passphrase string) (string, error) {
	raw, err := json.Marshal(map[string]string{"access_key": keys.AccessKey, "secret_key": keys.SecretKey})
	if err != nil {
		return "", err
	}
	rec, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return "", err
	}
	rec.SetWorkFactor(WorkFactor)
	var out bytes.Buffer
	enc, err := age.Encrypt(&out, rec)
	if err != nil {
		return "", err
	}
	if _, err := enc.Write(raw); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

// UnlockKeys opens keys locked by LockKeys. A wrong passphrase gives ErrPassphrase.
func UnlockKeys(locked, passphrase string) (Secrets, error) {
	sealed, err := base64.StdEncoding.DecodeString(locked)
	if err != nil {
		return Secrets{}, fmt.Errorf("the locked keys are altered")
	}
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return Secrets{}, err
	}
	id.SetMaxWorkFactor(WorkFactor)
	plain, err := age.Decrypt(bytes.NewReader(sealed), id)
	if err != nil {
		var none *age.NoIdentityMatchError
		if errors.As(err, &none) || errors.Is(err, age.ErrIncorrectIdentity) {
			return Secrets{}, ErrPassphrase
		}
		return Secrets{}, fmt.Errorf("the locked keys are altered (%v)", err)
	}
	raw, err := io.ReadAll(io.LimitReader(plain, 4<<10))
	if err != nil {
		return Secrets{}, fmt.Errorf("the locked keys are altered (%v)", err)
	}
	var k Secrets
	if json.Unmarshal(raw, &k) != nil || k.AccessKey == "" || k.SecretKey == "" {
		return Secrets{}, fmt.Errorf("the locked keys are altered")
	}
	return Secrets{AccessKey: k.AccessKey, SecretKey: k.SecretKey}, nil
}
