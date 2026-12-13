package httpapi

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/laihongyu-demo/ownings/server/internal/pairing"
	"github.com/laihongyu-demo/ownings/server/internal/store"
)

// deviceCookieName 是保存设备令牌的 Cookie。
const deviceCookieName = "ownings_device"

// isLocalRequest 判断请求是否来自本机（需求 7.17.1 的 L0）。
func isLocalRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// requireDevice 是 L1 鉴权中间件：本机放行，局域网需已配对设备。
//
// 只保护 /api/*：页面与静态资源仍然可以加载，
// 前端拿到 401 后展示「需要配对」的引导，而不是让用户看到白屏。
func (a *API) requireDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") ||
			path == "/api/pairing/claim" ||
			path == "/api/auth/state" {
			next.ServeHTTP(w, r)
			return
		}
		if isLocalRequest(r) {
			next.ServeHTTP(w, r)
			return
		}

		token := deviceTokenFrom(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "需要通过扫码配对访问")
			return
		}
		device, err := a.Store.FindActiveDeviceByHash(pairing.HashToken(token))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "配对已失效，请重新扫码")
			return
		}
		_ = a.Store.TouchDevice(device.ID)
		next.ServeHTTP(w, r)
	})
}

// deviceTokenFrom 依次尝试 Cookie 与 Authorization 头。
func deviceTokenFrom(r *http.Request) string {
	if c, err := r.Cookie(deviceCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// authState 告诉前端当前是否可以直接使用（本机或已配对）。
func (a *API) authState(w http.ResponseWriter, r *http.Request) {
	local := isLocalRequest(r)
	paired := false
	if token := deviceTokenFrom(r); token != "" {
		if _, err := a.Store.FindActiveDeviceByHash(pairing.HashToken(token)); err == nil {
			paired = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"local":      local,
		"paired":     paired,
		"authorized": local || paired,
	})
}

// createPairingSession 生成配对码与二维码（仅本机可调用）。
func (a *API) createPairingSession(w http.ResponseWriter, r *http.Request) {
	if !isLocalRequest(r) {
		writeError(w, http.StatusForbidden, "只能在运行服务的这台电脑上生成配对码")
		return
	}

	code, expiresAt, err := a.Pairing.IssueCode()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 二维码内容必须是**手机能访问到的地址**。
	// 用户在电脑上是通过 127.0.0.1 打开设置页的，若直接把 r.Host 写进二维码，
	// 手机扫到的是 loopback 地址，必然打不开。所以这里换成局域网 IP。
	target := "http://" + lanHost(r.Host) + "/#/pair?code=" + code
	qr, err := pairing.QRDataURL(target)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"code":        code,
		"url":         target,
		"qr_data_url": qr,
		"expires_at":  expiresAt.UTC().Format(time.RFC3339),
	})
}

// lanHost 把请求的 host:port 换成局域网 IP + 同一个端口。
// 找不到可用网卡时退回原 host（至少不会生成更糟的地址）。
func lanHost(requestHost string) string {
	ip := primaryLANIP()
	if ip == "" {
		return requestHost
	}
	_, port, err := net.SplitHostPort(requestHost)
	if err != nil || port == "" {
		return ip
	}
	return net.JoinHostPort(ip, port)
}

// primaryLANIP 返回本机的局域网 IPv4 地址（优先私有网段）。
func primaryLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil {
				continue
			}
			switch {
			case ip4.IsPrivate():
				return ip4.String() // 192.168/10./172.16-31 优先
			case iface.Flags&net.FlagPointToPoint == 0 && fallback == "":
				fallback = ip4.String()
			}
		}
	}
	return fallback
}

type claimRequest struct {
	Code       string `json:"code"`
	DeviceName string `json:"device_name"`
}

// claimPairing 用配对码换取设备令牌，并写入 HttpOnly Cookie。
func (a *API) claimPairing(w http.ResponseWriter, r *http.Request) {
	var req claimRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return
	}
	if !a.Pairing.ConsumeCode(strings.TrimSpace(req.Code)) {
		writeError(w, http.StatusBadRequest, "配对码无效或已过期，请在电脑上重新生成")
		return
	}

	name := strings.TrimSpace(req.DeviceName)
	if name == "" {
		name = deviceNameFrom(r)
	}

	days, err := a.Store.DeviceTokenDays()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	expiresAt := time.Now().UTC().AddDate(0, 0, days)

	token, hash, err := pairing.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	device, err := a.Store.CreatePairedDevice(name, hash, expiresAt)
	if err != nil {
		writeStoreError(w, err)
		return
	}

	// HTTP 环境下不能用 Secure，否则局域网明文本就无法写入 Cookie。
	http.SetCookie(w, &http.Cookie{
		Name:     deviceCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"device":     toDeviceDTO(*device),
		"expires_at": expiresAt.Format(time.RFC3339),
	})
}

// deviceNameFrom 用 User-Agent 猜一个设备名，省得用户手填。
func deviceNameFrom(r *http.Request) string {
	ua := r.UserAgent()
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iPhone"
	case strings.Contains(ua, "iPad"):
		return "iPad"
	case strings.Contains(ua, "Android"):
		return "Android 设备"
	default:
		return "未命名设备"
	}
}

type deviceDTO struct {
	ID         int64  `json:"id"`
	Name       string `json:"device_name"`
	PairedAt   string `json:"paired_at"`
	LastSeenAt string `json:"last_seen_at,omitempty"`
	ExpiresAt  string `json:"expires_at"`
	Revoked    bool   `json:"revoked"`
	Active     bool   `json:"active"`
}

func toDeviceDTO(d store.PairedDevice) deviceDTO {
	dto := deviceDTO{
		ID:        d.ID,
		Name:      d.DeviceName,
		PairedAt:  d.PairedAt.Format(time.RFC3339),
		ExpiresAt: d.ExpiresAt.Format(time.RFC3339),
		Revoked:   d.RevokedAt != nil,
		Active:    d.Active(time.Now().UTC()),
	}
	if d.LastSeenAt != nil {
		dto.LastSeenAt = d.LastSeenAt.Format(time.RFC3339)
	}
	return dto
}

func (a *API) listDevices(w http.ResponseWriter, _ *http.Request) {
	list, err := a.Store.ListPairedDevices()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]deviceDTO, 0, len(list))
	for _, d := range list {
		out = append(out, toDeviceDTO(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (a *API) revokeDevice(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.Store.RevokeDevice(id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked_id": id})
}

func (a *API) revokeAllDevices(w http.ResponseWriter, _ *http.Request) {
	n, err := a.Store.RevokeAllDevices()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": n})
}
