// web/web.go
package web

import (
	"SMSCall/config"
	"SMSCall/db"
	"SMSCall/sms"
	"context"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SystemStatusResponse struct {
	Reply string           `json:"Reply"`
	Data  SystemStatusData `json:"data"`
}

type SystemStatusData struct {
	Balance        ValueStatusPrompt `json:"balance"`
	IsGSMNetReg    ValueStatusPrompt `json:"isGSMNetReg"`
	IsSimCardExist ValueStatusPrompt `json:"isSimCardExist"`
	Operator       ValueStatusPrompt `json:"operator"`
	Rssi           ValueStatusPrompt `json:"rssi"`
	SignalQuality  ValueStatusPrompt `json:"signalQuality"`
	Uptime         ValueStatusPrompt `json:"uptime"`
}

type ValueStatusPrompt struct {
	Value  interface{} `json:"value"`
	Status string      `json:"status"`
	Prompt string      `json:"prompt"`
}

//go:embed admin
var embedFs embed.FS

// App 应用核心结构
type App struct {
	Engine    *gin.Engine
	SmsDev    *sms.SmsDev
	DB        *gorm.DB
	startTime time.Time
	pushData  *PushData
	httpPort  string
	serverMu  sync.Mutex
	server    *http.Server
}

// PushData 推送任务队列
type PushData struct {
	data map[string]NoteData
	mu   sync.RWMutex
}

type NoteData struct {
	Type     string `json:"type"`
	To       string `json:"to"`
	Text     string `json:"text"`
	Encoding string `json:"encoding"`
}

func NewPushData() *PushData {
	return &PushData{
		data: make(map[string]NoteData),
	}
}

func (p *PushData) Add(key string, data NoteData) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.data[key] = data
}

func (p *PushData) GetMin() (string, NoteData, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var minKey string
	var minID int64 = -1

	for k := range p.data {
		parts := strings.Split(k, "_")
		if len(parts) != 2 {
			continue
		}
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			continue
		}
		if minID == -1 || id < minID {
			minID = id
			minKey = k
		}
	}

	if minKey == "" {
		return "", NoteData{}, false
	}
	return minKey, p.data[minKey], true
}

func (p *PushData) Delete(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.data, key)
}

// NewApp 创建新应用实例
func NewApp() *App {
	return &App{
		DB:        db.DB,
		pushData:  NewPushData(),
		startTime: time.Now(),
		httpPort:  "8021",
	}
}

// Init 初始化应用
func (a *App) Init() error {
	a.loadConfig()
	a.setupRouter()
	a.setupSmsDev()
	go a.startRefresh()
	go a.startNoticePushService()
	return nil
}

func (a *App) loadConfig() {
	a.httpPort = a.GetSetting("httpPort", "8021")
}

func (a *App) setupRouter() {
	gin.SetMode(gin.ReleaseMode)
	a.Engine = gin.Default()
	a.Engine.Use(a.Cors())

	a.Engine.Any("/admin/*filepath", a.serveEmbedFS())
	a.Engine.GET("/", a.JumpWeb)
	a.Engine.POST("/cgi-bin/NoticePush", a.NoticePush)
	a.Engine.GET("/cgi-bin/SystemStatusSnapshot", a.SystemStatusSnapshot)
	a.Engine.GET("/cgi-bin/getSerialPort", a.GetSettings)
	a.Engine.GET("/cgi-bin/sysconfig", a.Sysconfig)
	a.Engine.GET("/cgi-bin/RevMessages", a.RevMessages)
	a.Engine.GET("/cgi-bin/SendMessages", a.SendMessages)
	a.Engine.GET("/cgi-bin/CallList", a.CallList)
	a.Engine.POST("/cgi-bin/SerialSetValue", a.SerialSetValue)
	a.Engine.POST("/cgi-bin/FeiSetValue", a.FeiSetValue)
	a.Engine.POST("/cgi-bin/FeiSetSetValue", a.FeiSetValue)
	a.Engine.POST("/cgi-bin/MoreSetValue", a.MoreSetValue)
	a.Engine.POST("/cgi-bin/HttpPortSetValue", a.HttpPortSetValue)
	a.Engine.GET("/cgi-bin/Restart", a.Restart)
}

func (a *App) serveEmbedFS() gin.HandlerFunc {
	fs := http.FileServer(http.FS(embedFs))
	return func(c *gin.Context) {
		fs.ServeHTTP(c.Writer, c.Request)
	}
}

// Cors 跨域中间件
func (a *App) Cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Content-Type,AccessToken,X-CSRF-Token, Authorization, Token")
		c.Header("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		c.Header("Access-Control-Expose-Headers", "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type")
		c.Header("Access-Control-Allow-Credentials", "true")
		if method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// JumpWeb 重定向到 admin
func (a *App) JumpWeb(c *gin.Context) {
	c.Redirect(http.StatusFound, "/admin")
}

// setupSmsDev 初始化短信设备
func (a *App) setupSmsDev() {
	err := a.Connect()
	if err != nil {
		fmt.Printf("连接短信设备失败: %v\n", err)
	} else {
		fmt.Println("短信设备连接成功")
	}
}

// Connect 连接短信设备
func (a *App) Connect() error {
	// 从配置文件加载配置
	if err := config.Load(); err != nil {
		return fmt.Errorf("加载配置文件失败: %w", err)
	}

	conf := config.GetTransportConfig()
	dev, err := sms.NewSmsDev(conf)
	if err != nil {
		return fmt.Errorf("创建设备失败: %w", err)
	}

	if err := dev.Init(); err != nil {
		return fmt.Errorf("设备初始化失败: %w", err)
	}
	a.SmsDev = dev
	return nil
}

// parseInt 安全解析整数
func (a *App) parseInt(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// startRefresh 后台刷新任务
func (a *App) startRefresh() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	var i int
	for range ticker.C {
		if i%60 == 59 && a.SmsDev != nil {
			a.SmsDev.CSQ, _ = a.SmsDev.GetCSQ()
		}

		// 10小时后停止
		if i > 36000 {
			break
		}
		i++
	}
}

// startNoticePushService 推送服务
func (a *App) startNoticePushService() {
	fmt.Println("电话短信服务已启动")
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		key, note, ok := a.pushData.GetMin()
		if !ok {
			continue
		}

		if note.Type == "Call" {
			a.handleCall(note, key)
		} else if note.Type == "SMS" {
			a.handleSms(note, key)
		}

		time.Sleep(3 * time.Second)
	}
}

func (a *App) handleCall(note NoteData, key string) {
	noAnswerSendSms := a.GetSetting("noAnswerSendSms", "禁用") == "启用"
	phoneTryNum := a.parseInt(a.GetSetting("phoneTryNum", "2"), 2)

	if a.SmsDev != nil {
		a.SmsDev.SetNoAnswerSendSms(noAnswerSendSms)
	}

	var call db.Call
	for i := 0; i < phoneTryNum; i++ {
		isLast := (i == phoneTryNum-1)
		d := a.SmsDev.Call(note.To, note.Text, isLast)
		if d.Content != "" {
			call = db.Call{
				Time:       d.Time,
				Status:     d.Status,
				To:         d.To,
				Content:    d.Content,
				CreateTime: d.CreateTime,
				Remark:     d.Remark,
			}
			a.DB.Create(&call)
		}
		if d.Status == "OK" {
			break
		}
		time.Sleep(3 * time.Second)
	}
	a.pushData.Delete(key)
}

func (a *App) handleSms(note NoteData, key string) {
	if a.SmsDev == nil {
		fmt.Printf("SmsDev 未初始化，无法发送短信: %s\n", note.To)
		a.pushData.Delete(key)
		return
	}

	msg, err := a.SmsDev.SendMsg(note.To, note.Text)
	if err != nil {
		fmt.Printf("发送短信失败: %v\n", err)
	}

	dbMsg := db.Messages{
		To:         msg.To,
		Content:    msg.Content,
		Remark:     msg.Remark,
		Type:       msg.Type,
		Status:     msg.Status,
		CreateTime: msg.CreateTime,
	}
	a.DB.Create(&dbMsg)
	a.pushData.Delete(key)
}

// NoticePush 接收推送任务
func (a *App) NoticePush(c *gin.Context) {
	var note NoteData
	if err := c.ShouldBindJSON(&note); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bad Request"})
		return
	}

	msgNum := a.getNextMsgNum()
	key := fmt.Sprintf("%s_%08d", strings.ToUpper(note.Type), msgNum)
	a.pushData.Add(key, note)

	c.JSON(http.StatusOK, gin.H{"Reply": "OK"})
}

func (a *App) getNextMsgNum() int {
	var count int64
	a.DB.Model(&db.Messages{}).Count(&count)
	return int(count) + 100
}
func (a *App) SystemStatusSnapshot(c *gin.Context) {
	data := a.getSystemStatusData()

	resp := SystemStatusResponse{
		Reply: "OK",
		Data:  data,
	}

	c.JSON(http.StatusOK, resp)
}

func (a *App) getSystemStatusData() SystemStatusData {
	var data SystemStatusData

	if a.SmsDev != nil {
		// Balance
		data.Balance = ValueStatusPrompt{
			Value:  a.SmsDev.Balance,
			Status: Ternary(a.SmsDev.Balance >= 10, "normal", "alarm"),
			Prompt: Ternary(a.SmsDev.Balance >= 10, "正常", "SIM卡账户余额不足"),
		}

		// IsGSMNetReg
		creg := a.SmsDev.CREG
		data.IsGSMNetReg = ValueStatusPrompt{
			Value:  a.cregValue(creg),
			Status: Ternary(creg == 1 || creg == 5, "normal", "alarm"),
			Prompt: "正常",
		}

		// IsSimCardExist
		data.IsSimCardExist = ValueStatusPrompt{
			Value:  a.cpinValue(a.SmsDev.CPINStatus),
			Status: Ternary(a.SmsDev.CPINStatus == "READY", "normal", "alarm"),
			Prompt: a.cpinValue(a.SmsDev.CPINStatus),
		}

		// Operator
		name := a.SmsDev.ServiceCenter.Name
		data.Operator = ValueStatusPrompt{
			Value:  name,
			Status: Ternary(name != "", "normal", "alarm"),
			Prompt: Ternary(name != "", name, "未识别"),
		}

		// RSSI
		csq := a.SmsDev.CSQ
		rssi := csq*2 - 113
		data.Rssi = ValueStatusPrompt{
			Value:  fmt.Sprintf("%ddBm", rssi),
			Status: Ternary(csq > 15 && csq < 99, "normal", "alarm"),
			Prompt: Ternary(csq > 15, "正常", "信号较差"),
		}

		// SignalQuality
		data.SignalQuality = ValueStatusPrompt{
			Value:  Ternary(csq > 15, "信号良", "信号差"),
			Status: Ternary(csq > 15, "normal", "alarm"),
			Prompt: Ternary(csq > 15, "正常", "信号较差"),
		}
	}

	// Uptime
	uptime := int(time.Since(a.startTime).Seconds())
	data.Uptime = ValueStatusPrompt{
		Value:  uptime,
		Status: "normal",
		Prompt: "正常",
	}

	return data
}

func Ternary[T any](cond bool, yes, no T) T {
	if cond {
		return yes
	}
	return no
}

func (a *App) cregValue(creg int) string {
	switch creg {
	case 0:
		return "未注册"
	case 1:
		return "已注册"
	case 2:
		return "未注册"
	case 3:
		return "注册被拒绝"
	case 4:
		return "未知"
	case 5:
		return "已注册漫游"
	case 6:
		return "注册本地网"
	case 7:
		return "注册漫游网"
	case 8:
		return "仅附着紧急承载业务"
	case 9:
		return "注册归属地"
	case 10:
		return "注册漫游地"
	case 11:
		return "仅紧急业务可用"
	default:
		return fmt.Sprintf("%d", creg)
	}
}

func (a *App) cpinValue(status string) string {
	switch status {
	case "READY":
		return "存在"
	case "SIM PIN":
		return "存在PIN码锁"
	case "SIM PUK":
		return "存在PUK码锁"
	case "SIM PIN2":
		return "存在PIN2码锁"
	case "SIM PUK2":
		return "存在PUK2码锁"
	case "SIM REMOVED":
		return "SIM卡未检出"
	default:
		return status
	}
}

// 通用设置读写
func (a *App) GetSetting(name, def string) string {
	var s db.Setting
	err := a.DB.Where("name = ?", name).First(&s).Error
	if err != nil {
		return def
	}
	return s.Value
}

func (a *App) SetSetting(name, value string) error {
	var s db.Setting
	err := a.DB.Where("name = ?", name).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a.DB.Create(&db.Setting{Name: name, Value: value}).Error
	}
	if err != nil {
		return err
	}
	return a.DB.Model(&db.Setting{}).Where("name = ?", name).Update("value", value).Error
}

// HTTP 接口
// GetSettings 返回串口设置（/cgi-bin/getSerialPort）
func (a *App) GetSettings(c *gin.Context) {
	settings := map[string]string{
		"SerialController": a.GetSetting("SerialController", "COM4"),
		"SerialBaudRate":   a.GetSetting("SerialBaudRate", "115200"),
		"SerialDataBits":   a.GetSetting("SerialDataBits", "8"),
		"SerialStopBits":   a.GetSetting("SerialStopBits", "1"),
		"SerialParity":     a.GetSetting("SerialParity", "N"),
		"httpPort":         a.GetSetting("httpPort", "8021"),
	}
	c.JSON(http.StatusOK, gin.H{
		"setting": settings,
		"time":    time.Now().Unix(),
		"msg":     "获取成功",
	})
}

// Sysconfig 返回扁平配置（/cgi-bin/sysconfig），兼容前端各设置页面直接读取字段
func (a *App) Sysconfig(c *gin.Context) {
	var settings []db.Setting
	a.DB.Find(&settings)
	r := make(map[string]string, len(settings)+3)
	for _, s := range settings {
		r[s.Name] = s.Value
	}
	if _, ok := r["httpPort"]; !ok {
		r["httpPort"] = "8021"
	}
	if _, ok := r["phoneTryNum"]; !ok {
		r["phoneTryNum"] = "2"
	}
	if _, ok := r["noAnswerSendSms"]; !ok {
		r["noAnswerSendSms"] = "禁用"
	}
	c.JSON(http.StatusOK, r)
}

func (a *App) RevMessages(c *gin.Context) {
	var msgs []db.Messages
	a.DB.Where("type = ?", "rev").Order("create_time desc").Limit(100).Find(&msgs)
	c.JSON(http.StatusOK, msgs)
}

func (a *App) SendMessages(c *gin.Context) {
	var msgs []db.Messages
	a.DB.Where("type = ?", "send").Order("create_time desc").Limit(100).Find(&msgs)
	c.JSON(http.StatusOK, msgs)
}

func (a *App) CallList(c *gin.Context) {
	var calls []db.Call
	a.DB.Order("create_time desc").Limit(100).Find(&calls)
	c.JSON(http.StatusOK, calls)
}

func (a *App) Restart(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"Reply": "OK"})
	go func() {
		time.Sleep(3 * time.Second)
		if runtime.GOOS == "windows" {
			// Windows: 停止并重新启动服务
			cmd := exec.Command("cmd", "/C", "sc stop smscall & ping -n 4 127.0.0.1 >nul & sc start smscall")
			_ = cmd.Run()
			return
		}
		cmd := exec.Command("systemctl", "restart", "smscall")
		if err := cmd.Run(); err != nil {
			fmt.Printf("重启服务失败: %v\n", err)
		}
	}()
}

// apiReply 返回兼容前端的大写 Reply 字段
func apiReply(c *gin.Context, ok bool) {
	if ok {
		c.JSON(http.StatusOK, gin.H{"Reply": "OK"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"Reply": "ERROR"})
}

func saveSettings(a *App, kv [][2]string) bool {
	for _, item := range kv {
		if err := a.SetSetting(item[0], item[1]); err != nil {
			fmt.Printf("保存配置失败 %s=%s: %v\n", item[0], item[1], err)
			return false
		}
	}
	return true
}

// SerialSetValue 保存串口配置到数据库并同步到 config.json
func (a *App) SerialSetValue(c *gin.Context) {
	var req struct {
		SerialController string `json:"SerialController"`
		SerialBaudRate   string `json:"SerialBaudRate"`
		SerialDataBits   string `json:"SerialDataBits"`
		SerialStopBits   string `json:"SerialStopBits"`
		SerialParity     string `json:"SerialParity"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bad Request"})
		return
	}

	ok := saveSettings(a, [][2]string{
		{"SerialController", req.SerialController},
		{"SerialBaudRate", req.SerialBaudRate},
		{"SerialDataBits", req.SerialDataBits},
		{"SerialStopBits", req.SerialStopBits},
		{"SerialParity", req.SerialParity},
	})
	if ok {
		baud := a.parseInt(req.SerialBaudRate, 115200)
		dataBits := a.parseInt(req.SerialDataBits, 8)
		stopBits := a.parseInt(req.SerialStopBits, 1)
		parity := req.SerialParity
		if parity == "" {
			parity = "N"
		}
		if err := config.UpdateSerial(req.SerialController, baud, dataBits, stopBits, parity); err != nil {
			fmt.Printf("写入 config.json 失败: %v\n", err)
			ok = false
		}
	}
	apiReply(c, ok)
}

// MoreSetValue 保存更多功能设置
func (a *App) MoreSetValue(c *gin.Context) {
	var req struct {
		FeiUpateCycleTime string `json:"feiUpateCycleTime"`
		FeiBalanceLow     string `json:"feiBalanceLow"`
		FeiBalanceNote    string `json:"feiBalanceNote"`
		FeiNotePhone      string `json:"feiNotePhone"`
		NoAnswerSendSms   string `json:"noAnswerSendSms"`
		PhoneTryNum       string `json:"phoneTryNum"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bad Request"})
		return
	}

	kv := [][2]string{
		{"noAnswerSendSms", req.NoAnswerSendSms},
		{"phoneTryNum", req.PhoneTryNum},
	}
	for _, item := range [][2]string{
		{"feiUpateCycleTime", req.FeiUpateCycleTime},
		{"feiBalanceLow", req.FeiBalanceLow},
		{"feiBalanceNote", req.FeiBalanceNote},
		{"feiNotePhone", req.FeiNotePhone},
	} {
		if item[1] != "" {
			kv = append(kv, item)
		}
	}
	apiReply(c, saveSettings(a, kv))
}

// HttpPortSetValue 保存 HTTP 端口
func (a *App) HttpPortSetValue(c *gin.Context) {
	var req struct {
		HttpPort string `json:"httpPort"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bad Request"})
		return
	}
	port, err := strconv.Atoi(strings.TrimSpace(req.HttpPort))
	if err != nil || port < 1 || port > 65535 {
		apiReply(c, false)
		return
	}
	apiReply(c, saveSettings(a, [][2]string{{"httpPort", strconv.Itoa(port)}}))
}

// FeiSetValue 保存余额查询设置
func (a *App) FeiSetValue(c *gin.Context) {
	var req struct {
		FeiNumber  string `json:"feiNumber"`
		FeiContent string `json:"feiContent"`
		FeiRegText string `json:"feiRegText"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bad Request"})
		return
	}
	ok := saveSettings(a, [][2]string{
		{"feiNumber", req.FeiNumber},
		{"feiContent", req.FeiContent},
		{"feiRegText", req.FeiRegText},
	})
	apiReply(c, ok)
}

// Run 启动服务（阻塞直到服务关闭）
func (a *App) Run() error {
	a.httpPort = a.GetSetting("httpPort", a.httpPort)
	addr := ":" + a.httpPort
	srv := &http.Server{Addr: addr, Handler: a.Engine}
	a.serverMu.Lock()
	a.server = srv
	a.serverMu.Unlock()

	fmt.Printf("API server listening at: 0.0.0.0:%s\n", a.httpPort)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("启动服务失败: %w", err)
	}
	return nil
}

// Shutdown 优雅关闭 HTTP 服务
func (a *App) Shutdown(ctx context.Context) error {
	a.serverMu.Lock()
	srv := a.server
	a.serverMu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}
