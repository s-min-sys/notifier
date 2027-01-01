package server

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/GizmoVault/gobare/base/errorx"
	"github.com/GizmoVault/gobare/base/logx"
	"github.com/gin-gonic/gin"
	sharepkg "github.com/s-min-sys/notifier-share/v2/pkg"
	"github.com/s-min-sys/notifier-share/v2/pkg/model"
	"github.com/s-min-sys/notifier/v2/internal/config"
)

func NewServer(cfg *config.Config, logger logx.Wrapper) *Server {
	if logger == nil {
		logger = logx.NewNopLoggerWrapper()
	}

	logger = logger.WithFields(logx.StringField(logx.ClsKey, "server"))

	if cfg == nil {
		logger.Fatal("no config")
	}

	s := &Server{
		cfg:    cfg,
		logger: logger,
	}

	s.init()

	return s
}

type Server struct {
	wg     sync.WaitGroup
	cfg    *config.Config
	logger logx.Wrapper

	senders sync.Map

	allSenders []model.SenderBy
}

func (s *Server) init() {
	for sender := range s.cfg.Senders {
		s.allSenders = append(s.allSenders, model.SenderBy(sender))
	}

	s.wg.Go(func() {
		sharepkg.RunCommandServer[model.TextMessage](s.cfg.Listens, "", s, nil, s.logger)
	})
}

func (s *Server) Wait() {
	s.wg.Wait()
}

func (s *Server) SendTextMessage(req *model.TextMessage, _ sharepkg.Storage) (err error) {
	if req.SenderBy != model.SenderByAll {
		return s.sendTextMessage(req)
	}

	var errorCount int

	m := make(map[string]string)

	for _, sender := range s.allSenders {
		req.SenderBy = sender

		err = s.sendTextMessage(req)
		if err != nil {
			errorCount++
		}

		ce := errorx.FromError(err)

		m[string(sender)] = fmt.Sprintf("%d: %s", ce.Code(), ce.GetMsg())
	}

	if errorCount == 0 {
		return nil
	}

	d, _ := json.Marshal(m)

	return errorx.NewEx(errorx.CodeErrFail, string(d))
}

func (s *Server) sendTextMessage(req *model.TextMessage) (err error) {
	if req.SenderBy == model.SenderByAll {
		return errorx.New(errorx.CodeErrInvalidState)
	}

	senderReq := &model.TextMessage{
		SenderBy: req.SenderBy,
		BizCode:  req.BizCode,
		ToType:   req.ToType,
		To:       req.To,
		FindOpts: req.FindOpts,
		Text:     req.Text,
	}

	err = s.trans(req.SenderBy, sharepkg.URLSendTextMessage, senderReq.ToJSONBytes(), nil)
	if err == nil {
		s.logger.Info("send text message success", logx.StringField("sendBy", string(req.SenderBy)))
	} else {
		s.logger.Error("send text message failed", logx.StringField("sendBy", string(req.SenderBy)),
			logx.ErrorField(err))
	}

	return err
}

func (s *Server) RegisterHandlers(_ *gin.RouterGroup) {

}

//
//
//

func (s *Server) dispatch4Error[T model.SendByGetterSetter](fn func(req T, storage sharepkg.Storage) error, req T,
	storage sharepkg.Storage) error {
	if req.GetSenderBy() != model.SenderByAll {
		return fn(req, storage)
	}

	var errorCount int

	m := make(map[string]string)

	for _, sender := range s.allSenders {
		req.SetSenderBy(sender)

		err := fn(req, storage)
		if err != nil {
			errorCount++
		}

		ce := errorx.FromError(err)

		m[string(sender)] = fmt.Sprintf("%d: %s", ce.Code(), ce.GetMsg())
	}

	if errorCount == 0 {
		return nil
	}

	d, _ := json.Marshal(m)

	return errorx.NewEx(errorx.CodeErrFail, string(d))
}

func (s *Server) dispatch4ErrorD[T model.SendByGetterSetter, D model.SendBySetter](
	fn func(req T, storage sharepkg.Storage) (ds []D, err error),
	req T,
	storage sharepkg.Storage,
) (ds []D, err error) {
	if req.GetSenderBy() != model.SenderByAll {
		return fn(req, storage)
	}

	var errorCount int

	m := make(map[string]string)

	for _, sender := range s.allSenders {
		req.SetSenderBy(sender)

		var cDs []D
		cDs, err = fn(req, storage)
		if err != nil {
			errorCount++
		} else {
			for idx := range cDs {
				cDs[idx].SetSenderBy(sender)

				ds = append(ds, cDs[idx])
			}
		}

		ce := errorx.FromError(err)

		m[string(sender)] = fmt.Sprintf("%d: %s", ce.Code(), ce.GetMsg())
	}

	if errorCount == 0 {
		return
	}

	d, _ := json.Marshal(m)

	if errorCount == len(s.allSenders) {
		err = errorx.NewEx(errorx.CodeErrFail, string(d))
	} else {
		err = errorx.NewEx(errorx.CodeErrPartSuccess, string(d))
	}

	return
}

func (s *Server) AddAdminUser(req *model.AdminUserAdd, storage sharepkg.Storage) error {
	return s.dispatch4Error(s.addAdminUser, req, storage)
}

func (s *Server) addAdminUser(req *model.AdminUserAdd, _ sharepkg.Storage) error {
	if req.SenderBy == model.SenderByAll {
		return errorx.New(errorx.CodeErrInvalidState)
	}

	return s.trans(req.SenderBy, sharepkg.URLAddAdminUser, req.ToJSONBytes(), nil)
}

func (s *Server) GetAdminUsers(req *model.AdminUserGet, storage sharepkg.Storage) (users []*model.UserG, err error) {
	return s.dispatch4ErrorD(s.getAdminUsers, req, storage)
}

func (s *Server) getAdminUsers(req *model.AdminUserGet, _ sharepkg.Storage) (users []*model.UserG, err error) {
	if req.SenderBy == model.SenderByAll {
		err = errorx.New(errorx.CodeErrInvalidState)

		return
	}

	err = s.trans(req.SenderBy, sharepkg.URLGetAdminUsers, req.ToJSONBytes(), &users)

	return
}

func (s *Server) AddUser(req *model.UserAdd, storage sharepkg.Storage) error {
	return s.dispatch4Error(s.addUser, req, storage)
}

func (s *Server) addUser(req *model.UserAdd, _ sharepkg.Storage) error {
	if req.SenderBy == model.SenderByAll {
		return errorx.New(errorx.CodeErrInvalidState)
	}

	return s.trans(req.SenderBy, sharepkg.URLAddUser, req.ToJSONBytes(), nil)
}

func (s *Server) GetUsers(req *model.UserGet, storage sharepkg.Storage) (users []*model.UserG, err error) {
	return s.dispatch4ErrorD(s.getUsers, req, storage)
}

func (s *Server) getUsers(req *model.UserGet, _ sharepkg.Storage) (users []*model.UserG, err error) {
	if req.SenderBy == model.SenderByAll {
		err = errorx.New(errorx.CodeErrInvalidState)

		return
	}

	err = s.trans(req.SenderBy, sharepkg.URLGetUsers, req.ToJSONBytes(), &users)

	return
}
