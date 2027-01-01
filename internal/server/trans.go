package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/GizmoVault/gobare/base/errorx"
	"github.com/GizmoVault/gobare/base/logx"
	"github.com/GizmoVault/gobare/responsex"
	"github.com/s-min-sys/notifier-share/v2/pkg/model"
)

func (s *Server) trans(senderBy model.SenderBy, urlPath string, body []byte, rResp any) (err error) {
	if senderBy == model.SenderByAll {
		return errorx.NewEx(errorx.CodeErrInvalidArgs, "senderBy cannot be all")
	}

	cli, u, err := s.getOrCreateClientForSenderID(senderBy)
	if err != nil {
		return err
	}

	rURL, err := url.JoinPath(u, urlPath)
	if err != nil {
		err = errorx.Wrap(errorx.CodeErrInvalidArgs, err)

		return
	}

	httpReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, rURL,
		bytes.NewReader(body))
	if err != nil {
		err = errorx.Wrap(errorx.CodeErrInternal, err)

		return
	}

	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := cli.Do(httpReq)
	if err != nil {
		err = errorx.Wrap(errorx.CodeErrFail, err)

		return
	}

	if httpResp == nil {
		err = errorx.NewEx(errorx.CodeErrFail, "httpResp cannot be nil")

		return
	}

	defer func() {
		_ = httpResp.Body.Close()
	}()

	if httpResp.StatusCode != http.StatusOK {
		err = errorx.NewEx(errorx.CodeErrInternal, fmt.Sprintf("http status code: %d", httpResp.StatusCode))

		return
	}

	var resp responsex.ResponseWrapper

	resp.Resp = rResp

	err = json.NewDecoder(httpResp.Body).Decode(&resp)
	if err != nil {
		err = errorx.Wrap(errorx.CodeErrInternal, err)

		return
	}

	if resp.Code != errorx.CodeSuccess {
		err = errorx.NewEx(resp.Code, resp.Message)
	}

	return
}

func (s *Server) getOrCreateClientForSenderID(senderID model.SenderBy) (cli *http.Client, senderURL string, err error) {
	senderURL, ok := s.cfg.Senders[string(senderID)]
	if !ok {
		s.logger.Error("sender not found", logx.StringField("senderID", string(senderID)))

		err = errorx.NewEx(errorx.CodeErrNotExists, fmt.Sprintf("no url for the %s", senderID))

		return
	}

	i, ok := s.senders.Load(senderID)
	if !ok {
		i, _ = s.senders.LoadOrStore(senderID, &http.Client{
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				DialContext: (&net.Dialer{
					Timeout:   30 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout: 10 * time.Second,
			},
			Timeout: 5 * time.Second,
		})
	}

	cli, ok = i.(*http.Client)
	if !ok {
		s.logger.Error("sender is not http client")

		err = errorx.NewEx(errorx.CodeErrInvalidState, "sender is not http client")

		s.senders.Delete(senderID)

		return
	}

	return
}
