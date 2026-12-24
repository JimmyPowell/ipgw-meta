package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/updater"
)

type renderer struct {
	mode outputMode
	out  io.Writer
	err  io.Writer
}

type envelope struct {
	SchemaVersion int        `json:"schema_version"`
	Command       string     `json:"command"`
	OK            bool       `json:"ok"`
	Data          any        `json:"-"`
	Error         *wireError `json:"-"`
}

// MarshalJSON makes the data/error exclusive-or invariant structural instead
// of relying on omitempty. A successful envelope always contains data (even
// when it is null), while a failed envelope always contains exactly one error.
func (e envelope) MarshalJSON() ([]byte, error) {
	if e.OK {
		return json.Marshal(struct {
			SchemaVersion int    `json:"schema_version"`
			Command       string `json:"command"`
			OK            bool   `json:"ok"`
			Data          any    `json:"data"`
		}{e.SchemaVersion, e.Command, true, e.Data})
	}
	wiredError := e.Error
	if wiredError == nil {
		wiredError = &wireError{Code: string(ipgw.CodeInternal), Details: wireErrorDetails{}}
	}
	return json.Marshal(struct {
		SchemaVersion int        `json:"schema_version"`
		Command       string     `json:"command"`
		OK            bool       `json:"ok"`
		Error         *wireError `json:"error"`
	}{e.SchemaVersion, e.Command, false, wiredError})
}

type wireError struct {
	Code      string           `json:"code"`
	Message   string           `json:"message"`
	Retryable bool             `json:"retryable"`
	Details   wireErrorDetails `json:"details"`
}

type wireErrorDetails struct {
	LockReason   string                  `json:"lock_reason,omitempty"`
	UpdateReason string                  `json:"update_reason,omitempty"`
	UpdateTarget string                  `json:"update_target,omitempty"`
	Interaction  *wireInteractionDetails `json:"interaction,omitempty"`
	ProtocolPart string                  `json:"protocol_part,omitempty"`
	HelpID       string                  `json:"help_id,omitempty"`
	Migration    *wireMigrationReport    `json:"migration,omitempty"`
	Kick         *wireKickResult         `json:"kick,omitempty"`
	LogoutAll    *wireLogoutAllResult    `json:"logout_all,omitempty"`
	Doctor       *wireDoctorReport       `json:"doctor,omitempty"`
	Import       *config.ImportReport    `json:"import,omitempty"`
}

type wireLogoutAllItem struct {
	Interface wireInterface `json:"interface"`
	Outcome   string        `json:"outcome"`
	Status    *wireStatus   `json:"status,omitempty"`
	Error     *wireError    `json:"error,omitempty"`
}

type wireLogoutAllResult struct {
	Items     []wireLogoutAllItem `json:"items"`
	Succeeded int                 `json:"succeeded"`
	Failed    int                 `json:"failed"`
}

type wireDoctorCheck struct {
	FailureStage    string `json:"failure_stage,omitempty"`
	SuspectedFakeIP bool   `json:"suspected_fake_ip,omitempty"`
	ID              string `json:"id"`
	Status          string `json:"status"`
	Summary         string `json:"summary"`
}

type wireDoctorReport struct {
	Version    string            `json:"version"`
	OS         string            `json:"os"`
	Arch       string            `json:"arch"`
	ConfigPath string            `json:"config_path,omitempty"`
	Probed     bool              `json:"probed"`
	Checks     []wireDoctorCheck `json:"checks"`
}

type wireKickItem struct {
	SessionID string     `json:"session_id"`
	Outcome   string     `json:"outcome"`
	Error     *wireError `json:"error,omitempty"`
}

type wireKickResult struct {
	Items     []wireKickItem `json:"items"`
	Succeeded int            `json:"succeeded"`
	Failed    int            `json:"failed"`
}

type wireOnlineSession struct {
	ID        string    `json:"id"`
	IP        *string   `json:"ip"`
	StartedAt time.Time `json:"started_at"`
	Location  string    `json:"location"`
}

type wireAccountSummary struct {
	Identity           ipgw.AccountIdentity `json:"identity"`
	Package            ipgw.PackageSummary  `json:"package"`
	OnlineSessionCount int                  `json:"online_session_count"`
	ObservedAt         time.Time            `json:"observed_at"`
}

type wireUsageRecord struct {
	StartedAt       time.Time `json:"started_at"`
	EndedAt         time.Time `json:"ended_at"`
	IP              *string   `json:"ip"`
	TrafficBytes    int64     `json:"traffic_bytes"`
	DurationSeconds int64     `json:"duration_seconds"`
}

type wireBillRecord struct {
	ID              string      `json:"id"`
	Cost            *ipgw.Money `json:"cost"`
	TrafficBytes    int64       `json:"traffic_bytes"`
	DurationSeconds int64       `json:"duration_seconds"`
	Date            string      `json:"date"`
}

type wireRechargeRecord struct {
	ID     string      `json:"id"`
	Amount *ipgw.Money `json:"amount"`
	PaidAt time.Time   `json:"paid_at"`
}

type wireMigrationReport struct {
	SourceCount int                     `json:"source_count"`
	Profiles    []wireMigrationProfile  `json:"profiles"`
	Conflicts   []wireMigrationConflict `json:"conflicts"`
	Warnings    []string                `json:"warnings"`
}

type wireMigrationProfile struct {
	Name               string `json:"name"`
	Source             string `json:"source"`
	CredentialStatus   string `json:"credential_status"`
	UsernameConfigured bool   `json:"username_configured"`
	Default            bool   `json:"default"`
}

type wireMigrationConflict struct {
	Profile string `json:"profile"`
	Reason  string `json:"reason"`
}

type wireInteractionDetails struct {
	ChallengeKind  ipgw.ChallengeKind      `json:"challenge_kind"`
	OriginMethod   ipgw.AuthMethod         `json:"origin_method"`
	Capability     []ipgw.CapabilityStatus `json:"capability_status"`
	SessionBinding string                  `json:"session_binding,omitempty"`
	ResumeMode     string                  `json:"resume_mode,omitempty"`
	TTYRequired    bool                    `json:"tty_required"`
	HelpID         string                  `json:"help_id,omitempty"`
}

// MarshalJSON is a final guard at the public wire boundary. Some command paths
// construct a wireError directly, so normalize the code and sensitive messages
// here as well as at the point where an SDK error is classified.
func (e wireError) MarshalJSON() ([]byte, error) {
	code := e.Code
	retryable := e.Retryable
	details := e.Details
	if !isPublicErrorCode(code) {
		code = string(ipgw.CodeInternal)
		retryable = false
		details = wireErrorDetails{}
	}
	details = sanitizeWireDetails(code, details)
	type encodedWireError struct {
		Code      string           `json:"code"`
		Message   string           `json:"message"`
		Retryable bool             `json:"retryable"`
		Details   wireErrorDetails `json:"details"`
	}
	return json.Marshal(encodedWireError{
		Code: code, Message: safeWireMessage(code), Retryable: retryable, Details: details,
	})
}

type wireStatus struct {
	Network    string              `json:"network"`
	Session    string              `json:"session"`
	Username   *string             `json:"username"`
	OnlineIP   *string             `json:"online_ip"`
	ObservedAt time.Time           `json:"observed_at"`
	Summary    *ipgw.OnlineSummary `json:"summary"`
}

type wireLoginResult struct {
	Outcome string     `json:"outcome"`
	Status  wireStatus `json:"status"`
}

type wireLogoutResult struct {
	Outcome string     `json:"outcome"`
	Status  wireStatus `json:"status"`
}

type wireInterface struct {
	Name  string `json:"name"`
	Index int    `json:"index"`
	IP    string `json:"ip"`
}

func (r renderer) success(command string, data any) int {
	if r.mode == outputJSON {
		if !r.encode(envelope{SchemaVersion: 1, Command: command, OK: true, Data: data}) {
			return 1
		}
	}
	return 0
}

func (r renderer) failure(command string, err error) int {
	return r.failureWithDetails(command, err, wireErrorDetails{})
}

func (r renderer) failureWithDetails(command string, err error, supplied wireErrorDetails) int {
	code, retryable, details := wireErrorOf(err)
	if command == "keepalive.run" && code == "config" {
		details.LockReason = supplied.LockReason
	}
	if command == "update" {
		details.UpdateReason, details.UpdateTarget = supplied.UpdateReason, supplied.UpdateTarget
	}
	if code == string(ipgw.CodeConfig) && supplied.Migration != nil {
		details.Migration = supplied.Migration
	}
	if supplied.Kick != nil {
		details.Kick = supplied.Kick
	}
	if supplied.LogoutAll != nil {
		details.LogoutAll = supplied.LogoutAll
	}
	if supplied.Doctor != nil {
		details.Doctor = supplied.Doctor
	}
	if supplied.Import != nil {
		details.Import = supplied.Import
	}
	message := wireErrorMessage(err, code)
	if r.mode == outputJSON {
		if !r.encode(envelope{
			SchemaVersion: 1, Command: command, OK: false,
			Error: &wireError{Code: code, Message: message, Retryable: retryable, Details: details},
		}) {
			return 1
		}
	} else {
		if specific := updateErrorMessages[details.UpdateReason]; specific != "" {
			message = specific
		}
		_, _ = fmt.Fprintf(r.err, "Error: %s\n", message)
		if command == "keepalive.run" && code == string(ipgw.CodeAuthentication) {
			fmt.Fprintln(r.err, "保活已退出。"+keepaliveAdvice(details.HelpID)+"处理后请重新启动保活。")
			if details.HelpID != "" {
				fmt.Fprintln(r.err, "帮助编号", details.HelpID)
			}
		} else if code == string(ipgw.CodeProtocolChanged) && (command == "login" || command == "logout") {
			switch details.ProtocolPart {
			case "gateway_logout":
				fmt.Fprintln(r.err, "无法识别网关注销响应。请先用 ipgw-meta status 核对当前出口状态。")
			case "cas_login":
				fmt.Fprintln(r.err, "无法识别统一身份认证页面或响应，暂时无法判断凭据是否有效。")
			case "gateway_activation":
				fmt.Fprintln(r.err, "无法识别网关激活响应。请先用 ipgw-meta status 核对当前出口状态。")
			}
		} else if code == string(ipgw.CodeInteractionRequired) {
			if command == "keepalive.run" {
				fmt.Fprintln(r.err, "保活已退出。请先完成官方人工验证，再重新启动保活。")
			}
			r.interactionHelp(details.Interaction)
		} else if code == string(ipgw.CodeAuthentication) && details.HelpID != "" {
			r.businessErrorHelp(details.HelpID)
		} else if code == string(ipgw.CodeSessionConflict) && command == "keepalive.run" {
			fmt.Fprintln(r.err, "其他账号在线，保活已退出。请先核对账号、出口和认证方式，确需换号时手动使用 login --switch。")
		} else if code == string(ipgw.CodeSessionConflict) {
			_, _ = fmt.Fprintln(r.err, "Hint: Another account is currently online. Run 'ipgw-meta login -s' to log it out and switch.")
		} else if code == string(ipgw.CodeConfig) && needsProfileHint(command, err) {
			_, _ = fmt.Fprintln(r.err, "Hint: Run 'ipgw-meta profile add campus --username <ID> --default' to save an account.")
		} else if code == string(ipgw.CodeNetwork) && isTimeoutFailure(err, message) {
			if command != "doctor" {
				fmt.Fprintln(r.err, "Hint: Run 'ipgw-meta doctor --probe' to check the gateway.")
			}
			fmt.Fprintln(r.err, "FAQ:", networkFAQ)
		}
	}
	return exitCode(err)
}

// updateErrorMessages replaces the generic text of the shared error codes in
// human output. JSON keeps the fixed message of each code.
var updateErrorMessages = map[string]string{
	updateNotWritable:   "installation directory is not writable",
	updateUnsafeLayout:  "installation layout could not be confirmed",
	updateInstallFailed: "update could not be installed",
	updateVerification:  "update verification failed",
}

func needsProfileHint(command string, err error) bool {
	switch command {
	case "update", "profile.import", "profile.export", "keepalive.run", "keepalive.systemd":
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "profile")
}

func (r renderer) encode(value any) bool {
	if err := json.NewEncoder(r.out).Encode(value); err != nil {
		_, _ = fmt.Fprintln(r.err, "Error: unable to write JSON output")
		return false
	}
	return true
}

func (r renderer) interactionHelp(interaction *wireInteractionDetails) {
	if interaction == nil {
		_, _ = fmt.Fprintln(r.err, "Complete the required verification in the official NEU portal, then rerun login.")
		return
	}
	switch interaction.ResumeMode {
	case "retry_in_tty":
		_, _ = fmt.Fprintln(r.err, "Retry from a terminal connected to both stdin and stderr. SSH with a TTY is supported; no desktop GUI is required, and a terminal QR code can be scanned from another device.")
	case "restart":
		_, _ = fmt.Fprintln(r.err, "Restart the login command to request a new verification session.")
	case "official_portal":
		_, _ = fmt.Fprintln(r.err, "Complete the required verification in the official NEU portal, then rerun login.")
	default:
		if interaction.TTYRequired {
			_, _ = fmt.Fprintln(r.err, "Retry from a terminal connected to both stdin and stderr. SSH with a TTY is supported; no desktop GUI is required.")
		} else {
			_, _ = fmt.Fprintln(r.err, "Complete the required verification in the official NEU portal, then rerun login.")
		}
	}
	if interaction.HelpID != "" {
		_, _ = fmt.Fprintf(r.err, "Help ID: %s\n", interaction.HelpID)
	}
}

func keepaliveAdvice(id string) string {
	switch id {
	case ipgw.HelpIDArrearage:
		return "账号欠费，请通过官方渠道充值。"
	case ipgw.HelpIDReconnect:
		return "请重连 Wi-Fi 或有线网络，必要时更新 DHCP。"
	case ipgw.HelpIDDeviceLimit:
		return "在线设备已达上限，请核对账号并下线不需要的设备。"
	case ipgw.HelpIDCASCredentials:
		return "统一认证未接受账号或凭据，请检查 Profile 和凭据来源。"
	default:
		return "认证失败，请检查账号、凭据和官方门户。"
	}
}

func (r renderer) businessErrorHelp(helpID string) {
	switch helpID {
	case ipgw.HelpIDCASCredentials:
		_, _ = fmt.Fprintln(r.err, "Hint: CAS rejected the account or credentials. Check the selected profile and credential source.")
	case ipgw.HelpIDArrearage:
		_, _ = fmt.Fprintln(r.err, "Hint: The campus network account appears to be in arrears. Recharge via the official NEU portal, then retry login.")
	case ipgw.HelpIDReconnect:
		_, _ = fmt.Fprintln(r.err, "Hint: Reconnect the network interface (or renew DHCP), then retry login.")
	case ipgw.HelpIDDeviceLimit:
		_, _ = fmt.Fprintln(r.err, "Hint: Online device limit reached. Run 'ipgw-meta session list' and 'ipgw-meta session kick <id>' to free a slot.")
	default:
		return
	}
	_, _ = fmt.Fprintf(r.err, "Help ID: %s\n", helpID)
}

func isTimeoutFailure(err error, message string) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || message == "operation timed out" {
		return true
	}
	type timeoutError interface {
		Timeout() bool
	}
	var te timeoutError
	return errors.As(err, &te) && te.Timeout()
}

const networkFAQ = "https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/runbooks/tun-troubleshooting.md"

func wireErrorOf(err error) (string, bool, wireErrorDetails) {
	if errors.Is(err, context.Canceled) {
		return string(ipgw.CodeNetwork), false, wireErrorDetails{}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return string(ipgw.CodeNetwork), true, wireErrorDetails{}
	}
	var sdkErr *ipgw.Error
	if errors.As(err, &sdkErr) {
		code := string(sdkErr.Code)
		if !isPublicErrorCode(code) {
			return string(ipgw.CodeInternal), false, wireErrorDetails{}
		}
		return code, sdkErr.Retryable, wireErrorDetailsOf(sdkErr.Code, sdkErr.Details)
	}
	return string(ipgw.CodeInternal), false, wireErrorDetails{}
}

func wireErrorDetailsOf(code ipgw.ErrorCode, details ipgw.ErrorDetails) wireErrorDetails {
	switch code {
	case ipgw.CodeInteractionRequired:
		if details.Interaction == nil {
			return wireErrorDetails{}
		}
		interaction := details.Interaction
		candidate := wireErrorDetails{Interaction: &wireInteractionDetails{
			ChallengeKind: interaction.Challenge, OriginMethod: interaction.OriginMethod,
			Capability: interaction.Capability, SessionBinding: interaction.SessionBinding,
			ResumeMode: interaction.ResumeMode, TTYRequired: interaction.TTYRequired,
			HelpID: interaction.HelpID,
		}}
		return sanitizeWireDetails(string(code), candidate)
	case ipgw.CodeProtocolChanged:
		return sanitizeWireDetails(string(code), wireErrorDetails{ProtocolPart: details.ProtocolPart})
	case ipgw.CodeAuthentication:
		return sanitizeWireDetails(string(code), wireErrorDetails{HelpID: details.HelpID})
	}
	return wireErrorDetails{}
}

func wireErrorMessage(err error, code string) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "operation canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "operation timed out"
	default:
		return safeWireMessage(code)
	}
}

func safeWireMessage(code string) string {
	switch code {
	case string(ipgw.CodeInvalidArgument):
		return "invalid arguments"
	case string(ipgw.CodeConfig):
		return "configuration error"
	case string(ipgw.CodeNetwork):
		return "network request failed"
	case string(ipgw.CodeAuthentication):
		return "authentication failed"
	case string(ipgw.CodeSessionConflict):
		return "another account is already online"
	case string(ipgw.CodeProtocolChanged):
		return "gateway protocol changed"
	case string(ipgw.CodeInteractionRequired):
		return "login requires human verification"
	case string(ipgw.CodeUnsupported):
		return "operation is unsupported"
	case string(ipgw.CodeInternal):
		return "internal error"
	default:
		return "internal error"
	}
}

func sanitizeWireDetails(code string, details wireErrorDetails) wireErrorDetails {
	var clean wireErrorDetails
	clean.UpdateReason, clean.UpdateTarget = sanitizeUpdateDetails(ipgw.ErrorCode(code), details)
	switch ipgw.ErrorCode(code) {
	case ipgw.CodeInteractionRequired:
		clean.Interaction = sanitizeInteraction(details.Interaction)
	case ipgw.CodeProtocolChanged:
		clean.ProtocolPart = sanitizeProtocolPart(details.ProtocolPart)
	case ipgw.CodeAuthentication:
		clean.HelpID = sanitizeBusinessHelpID(details.HelpID)
	case ipgw.CodeConfig:
		if details.LockReason == "busy" || details.LockReason == "unavailable" {
			clean.LockReason = details.LockReason
		}
		clean.Import = details.Import
		if details.Migration != nil {
			clean.Migration = details.Migration
		}
	}
	if details.Kick != nil {
		clean.Kick = sanitizeWireKick(details.Kick)
	}
	if details.LogoutAll != nil {
		clean.LogoutAll = sanitizeWireLogoutAll(details.LogoutAll)
	}
	if details.Doctor != nil {
		clean.Doctor = sanitizeWireDoctor(details.Doctor)
	}
	return clean
}

func sanitizeUpdateDetails(code ipgw.ErrorCode, details wireErrorDetails) (reason, target string) {
	switch {
	case code == ipgw.CodeConfig && details.UpdateReason == updateNotWritable:
		switch updater.UpdateTarget(details.UpdateTarget) {
		case updater.TargetInstallRoot, updater.TargetBinDir, updater.TargetProgramDir:
			target = details.UpdateTarget
		}
	case code == ipgw.CodeConfig && details.UpdateReason == updateUnsafeLayout,
		code == ipgw.CodeInternal && details.UpdateReason == updateInstallFailed,
		code == ipgw.CodeProtocolChanged && details.UpdateReason == updateVerification:
	default:
		return "", ""
	}
	return details.UpdateReason, target
}

func sanitizeWireLogoutAll(value *wireLogoutAllResult) *wireLogoutAllResult {
	if value == nil {
		return nil
	}
	items := make([]wireLogoutAllItem, 0, len(value.Items))
	for _, item := range value.Items {
		outcome := item.Outcome
		if outcome != string(ipgw.LogoutLoggedOut) && outcome != string(ipgw.LogoutAlreadyOffline) && outcome != "failed" {
			outcome = "failed"
		}
		cleanItem := wireLogoutAllItem{
			Interface: item.Interface,
			Outcome:   outcome,
		}
		if item.Status != nil {
			st := *item.Status
			cleanItem.Status = &st
		}
		if item.Error != nil {
			errCopy := *item.Error
			cleanItem.Error = &errCopy
		}
		items = append(items, cleanItem)
	}
	return &wireLogoutAllResult{
		Items:     items,
		Succeeded: value.Succeeded,
		Failed:    value.Failed,
	}
}

func sanitizeWireDoctor(value *wireDoctorReport) *wireDoctorReport {
	if value == nil {
		return nil
	}
	checks := make([]wireDoctorCheck, 0, len(value.Checks))
	for _, chk := range value.Checks {
		status := chk.Status
		if status != "pass" && status != "warn" && status != "fail" {
			status = "fail"
		}
		clean := wireDoctorCheck{ID: chk.ID, Status: status, Summary: chk.Summary}
		if chk.ID == "gateway" && status == "fail" {
			if _, ok := probeAdvice[chk.FailureStage]; ok {
				clean.FailureStage = chk.FailureStage
				clean.SuspectedFakeIP = chk.FailureStage == "tcp" && chk.SuspectedFakeIP
			}
		}
		checks = append(checks, clean)
	}
	return &wireDoctorReport{
		Version:    value.Version,
		OS:         value.OS,
		Arch:       value.Arch,
		ConfigPath: value.ConfigPath,
		Probed:     value.Probed,
		Checks:     checks,
	}
}

func sanitizeWireKick(value *wireKickResult) *wireKickResult {
	if value == nil {
		return nil
	}
	items := make([]wireKickItem, 0, len(value.Items))
	for _, item := range value.Items {
		outcome := item.Outcome
		if outcome != string(ipgw.KickOutcomeKicked) && outcome != string(ipgw.KickOutcomeFailed) {
			outcome = string(ipgw.KickOutcomeFailed)
		}
		cleanItem := wireKickItem{
			SessionID: item.SessionID,
			Outcome:   outcome,
		}
		if item.Error != nil {
			errCopy := *item.Error
			cleanItem.Error = &errCopy
		}
		items = append(items, cleanItem)
	}
	return &wireKickResult{
		Items:     items,
		Succeeded: value.Succeeded,
		Failed:    value.Failed,
	}
}

func sanitizeInteraction(value *wireInteractionDetails) *wireInteractionDetails {
	if value == nil || !isAuthMethod(value.OriginMethod) {
		return nil
	}
	challenge := value.ChallengeKind
	if !isChallengeKind(challenge) {
		challenge = ipgw.ChallengeUnknown
	}
	capabilities := make([]ipgw.CapabilityStatus, 0, len(value.Capability))
	seen := make(map[ipgw.CapabilityStatus]struct{}, len(value.Capability))
	for _, capability := range value.Capability {
		if !isCapabilityStatus(capability) {
			continue
		}
		if _, duplicate := seen[capability]; duplicate {
			continue
		}
		seen[capability] = struct{}{}
		capabilities = append(capabilities, capability)
	}
	return &wireInteractionDetails{
		ChallengeKind:  challenge,
		OriginMethod:   value.OriginMethod,
		Capability:     capabilities,
		SessionBinding: sanitizeSessionBinding(value.SessionBinding),
		ResumeMode:     sanitizeResumeMode(value.ResumeMode),
		TTYRequired:    value.TTYRequired,
		HelpID:         sanitizeHelpID(value.HelpID),
	}
}

func isAuthMethod(method ipgw.AuthMethod) bool {
	return method == ipgw.AuthMethodPassword || method == ipgw.AuthMethodTerminalQR
}

func isChallengeKind(challenge ipgw.ChallengeKind) bool {
	switch challenge {
	case ipgw.ChallengeSMSOTP, ipgw.ChallengeDeviceVerification, ipgw.ChallengeAccountSetup,
		ipgw.ChallengeQRApproval, ipgw.ChallengeUnknown:
		return true
	default:
		return false
	}
}

func isCapabilityStatus(status ipgw.CapabilityStatus) bool {
	switch status {
	case ipgw.CapabilityObservedAnonymous, ipgw.CapabilitySyntheticCovered,
		ipgw.CapabilityLiveUnverified, ipgw.CapabilityLiveVerified,
		ipgw.CapabilitySupported, ipgw.CapabilityDetectedOnly, ipgw.CapabilityUnknown:
		return true
	default:
		return false
	}
}

func sanitizeSessionBinding(value string) string {
	if value == "cas_session" {
		return value
	}
	return ""
}

func sanitizeResumeMode(value string) string {
	switch value {
	case "retry_in_tty", "restart", "official_portal":
		return value
	default:
		return ""
	}
}

func sanitizeHelpID(value string) string {
	switch value {
	case "AUTH-QR-001", "AUTH-SMS-001", "AUTH-DEVICE-001", "AUTH-UNKNOWN-001", "AUTH-CHALLENGE-001":
		return value
	default:
		return ""
	}
}

func sanitizeBusinessHelpID(value string) string {
	return ipgw.BusinessHelpIDOf(&ipgw.Error{Code: ipgw.CodeAuthentication, Details: ipgw.ErrorDetails{HelpID: value}})
}

func sanitizeProtocolPart(value string) string {
	switch value {
	case "cas_login", "cas_qr", "gateway_status", "gateway_activation", "gateway_logout", "gateway_key", "redirect",
		"dashboard_sso", "dashboard_home", "dashboard_kick", "dashboard_log":
		return value
	default:
		return ""
	}
}

func isPublicErrorCode(code string) bool {
	switch ipgw.ErrorCode(code) {
	case ipgw.CodeInvalidArgument, ipgw.CodeConfig, ipgw.CodeNetwork,
		ipgw.CodeAuthentication, ipgw.CodeSessionConflict, ipgw.CodeProtocolChanged,
		ipgw.CodeInteractionRequired, ipgw.CodeUnsupported, ipgw.CodeInternal:
		return true
	default:
		return false
	}
}

func exitCode(err error) int {
	if errors.Is(err, context.Canceled) {
		return 130
	}
	switch ipgw.CodeOf(err) {
	case ipgw.CodeInvalidArgument, ipgw.CodeConfig:
		return 2
	case ipgw.CodeNetwork:
		return 3
	case ipgw.CodeAuthentication:
		return 4
	case ipgw.CodeSessionConflict:
		return 5
	case ipgw.CodeProtocolChanged:
		return 6
	case ipgw.CodeInteractionRequired:
		return 7
	case ipgw.CodeUnsupported:
		return 2
	default:
		return 1
	}
}

func toWireStatus(status ipgw.Status) wireStatus {
	wired := wireStatus{
		Network: string(status.Network), Session: string(status.Session),
		ObservedAt: status.ObservedAt.UTC(), Summary: status.Summary,
	}
	if status.Username != "" {
		username := status.Username
		wired.Username = &username
	}
	if status.OnlineIP.IsValid() {
		ip := status.OnlineIP.String()
		wired.OnlineIP = &ip
	}
	return wired
}

func toWireLogin(result ipgw.LoginResult) wireLoginResult {
	return wireLoginResult{Outcome: string(result.Outcome), Status: toWireStatus(result.Status)}
}

func toWireLogout(result ipgw.LogoutResult) wireLogoutResult {
	return wireLogoutResult{Outcome: string(result.Outcome), Status: toWireStatus(result.Status)}
}

func toWireInterfaces(interfaces []ipgw.Interface) []wireInterface {
	result := make([]wireInterface, 0, len(interfaces))
	for _, iface := range interfaces {
		result = append(result, wireInterface{Name: iface.Name, Index: iface.Index, IP: iface.IP.String()})
	}
	return result
}

func toWireOnlineSessions(sessions []ipgw.OnlineSession) []wireOnlineSession {
	result := make([]wireOnlineSession, 0, len(sessions))
	for _, session := range sessions {
		item := wireOnlineSession{
			ID:        session.ID,
			StartedAt: session.StartedAt.UTC(),
			Location:  session.Location,
		}
		if session.IP.IsValid() {
			ip := session.IP.String()
			item.IP = &ip
		}
		result = append(result, item)
	}
	return result
}

func toWireAccountSummary(summary ipgw.AccountSummary) wireAccountSummary {
	return wireAccountSummary{
		Identity:           summary.Identity,
		Package:            summary.Package,
		OnlineSessionCount: summary.OnlineSessionCount,
		ObservedAt:         summary.ObservedAt.UTC(),
	}
}

func toWireKickResult(result ipgw.SessionKickResult) wireKickResult {
	items := make([]wireKickItem, 0, len(result.Items))
	for _, item := range result.Items {
		wired := wireKickItem{
			SessionID: item.SessionID,
			Outcome:   string(item.Outcome),
		}
		if item.Error != nil {
			code, retryable, details := wireErrorOf(item.Error)
			wired.Error = &wireError{
				Code:      code,
				Message:   wireErrorMessage(item.Error, code),
				Retryable: retryable,
				Details:   details,
			}
		}
		items = append(items, wired)
	}
	return wireKickResult{
		Items:     items,
		Succeeded: result.Succeeded,
		Failed:    result.Failed,
	}
}

func toWireUsageRecords(records []ipgw.UsageRecord) []wireUsageRecord {
	out := make([]wireUsageRecord, 0, len(records))
	for _, item := range records {
		wired := wireUsageRecord{
			StartedAt:       item.StartedAt.UTC(),
			EndedAt:         item.EndedAt.UTC(),
			TrafficBytes:    item.TrafficBytes,
			DurationSeconds: item.DurationSeconds,
		}
		if item.IP.IsValid() {
			ip := item.IP.String()
			wired.IP = &ip
		}
		out = append(out, wired)
	}
	return out
}

func toWireBillRecords(records []ipgw.BillRecord) []wireBillRecord {
	out := make([]wireBillRecord, 0, len(records))
	for _, item := range records {
		out = append(out, wireBillRecord{
			ID:              item.ID,
			Cost:            item.Cost,
			TrafficBytes:    item.TrafficBytes,
			DurationSeconds: item.DurationSeconds,
			Date:            item.Date,
		})
	}
	return out
}

func toWireRechargeRecords(records []ipgw.RechargeRecord) []wireRechargeRecord {
	out := make([]wireRechargeRecord, 0, len(records))
	for _, item := range records {
		out = append(out, wireRechargeRecord{
			ID:     item.ID,
			Amount: item.Amount,
			PaidAt: item.PaidAt.UTC(),
		})
	}
	return out
}
