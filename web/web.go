package web

import (
	"SMSCall/config"
	"SMSCall/db"
	"SMSCall/sms"
	"embed"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var WEB *gin.Engine

var SMS sms.SmsDev
var (
	//go:embed admin
	embedFs embed.FS
)

func init() {
	var err error
	isFirst := GetValue("isFirst", "1")
	if isFirst == "1" {
		SetValue("isFirst", "0")
	}

	if err != nil {
		fmt.Printf("获取串口列表失败\n")
	}
	time.Sleep(1 * time.Second)

	err = Connect()
	if err != nil {
		fmt.Printf("连接失败!")
	} else {
		go Refresh()
	}

	go func() {
		pushdata.NoteDatas = make(map[string]NoteData)
		defer func() {
			recover()
			fmt.Printf("准备重启后台发送服务...\n")
			time.Sleep(60 * time.Second)
			NoticePushService()
		}()
		time.Sleep(1 * time.Second)
		NoticePushService()
	}()

}

var StartTime time.Time

type PushData struct {
	NoteDatas map[string]NoteData
	Lock      sync.Mutex
}

var pushdata PushData
var msgNum = 100

func Cors() gin.HandlerFunc {
	return func(context *gin.Context) {
		method := context.Request.Method
		context.Header("Access-Control-Allow-Origin", "*")
		context.Header("Access-Control-Allow-Headers", "Content-Type,AccessToken,X-CSRF-Token, Authorization, Token")
		context.Header("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		context.Header("Access-Control-Expose-Headers", "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type")
		context.Header("Access-Control-Allow-Credentials", "true")
		if method == "OPTIONS" {
			context.AbortWithStatus(http.StatusNoContent)
		}
		context.Next()
	}
}

var inRefresh bool

func Refresh() {
	var i int
	if inRefresh {
		return
	}
	defer func() {
		recover()
		fmt.Println("错误退出刷新")
		inRefresh = false
	}()
	inRefresh = true
	for {

		if i%60 == 59 {
			SMS.CSQ = SMS.GetCSQ()
		}

		if i%1200 == 1199 {
			//SMS.ReadMsgAll()
			//for _, m := range SMS.Messages {
			//	var msg db.Messages
			//	msg.From = m.From
			//	msg.To = m.To
			//	msg.CreateTime = m.Date
			//	msg.Content = m.Contenet
			//	msg.Type = "rev"
			//	msg.Status = "OK"
			//	db.DB.Where(db.Messages{From: m.From, CreateTime: m.Date}).FirstOrCreate(&msg)
			//}
			//SMS.DelMsgAll()
		}
		time.Sleep(1 * time.Second)
		// 10小时后停止后台刷新增加系统稳定性
		if i > 36000 {
			break
		}
		i++
	}
}
func JumpWeb(c *gin.Context) {
	c.Redirect(http.StatusFound, "/admin")
}
func WebRun() {
	StartTime = time.Now()

	gin.SetMode(gin.ReleaseMode)
	WEB = gin.Default()
	WEB.Use(Cors())
	WEB.Any("/admin/*filepath", func(c *gin.Context) {
		staticServer := http.FileServer(http.FS(embedFs))
		staticServer.ServeHTTP(c.Writer, c.Request)
	})
	WEB.GET("/", JumpWeb)
	WEB.POST("/cgi-bin/NoticePush", NoticePush)
	WEB.Any("/cgi-bin/SystemStatusSnapshot", SystemStatusSnapshot)
	WEB.GET("/cgi-bin/getSerialPort", SetSerialPort)
	WEB.GET("/cgi-bin/sysconfig", Sysconfig)
	WEB.GET("/cgi-bin/RevMessages", RevMessages)
	WEB.GET("/cgi-bin/SendMessages", SendMessages)
	WEB.GET("/cgi-bin/CallList", CallList)
	WEB.POST("/cgi-bin/SerialSetValue", SerialSetValue)
	WEB.POST("/cgi-bin/FeiSetSetValue", FeiSetValue)
	WEB.POST("/cgi-bin/MoreSetValue", MoreSetValue)
	WEB.POST("/cgi-bin/HttpPortSetValue", HttpPortSetValue)
	WEB.GET("/cgi-bin/Restart", Restart)

	port := GetSetting("httpPort", "8021")
	WEB.Run(fmt.Sprintf("0.0.0.0:%s", port))
}

type NoteData struct {
	Type     string
	To       string
	Text     string
	Encoding string
}

type SerialSet struct {
	SerialController string `json:"SerialController"`
	SerialBaudRate   string `json:"SerialBaudRate"`
	SerialDataBits   string `json:"SerialDataBits"`
	SerialStopBits   string `json:"SerialStopBits"`
	SerialParity     string `json:"SerialParity"`
}

type SysInfo struct {
	Uptime struct {
		Value  int    `json:"value"`
		Status string `json:"status"`
		Prompt string `json:"prompt"`
	} `json:"uptime"`
	CpuUsage struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"cpuUsage"`
	MaxCpuUsage struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"maxCpuUsage"`
	RamUsage struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"ramUsage"`
	MaxRamUsage struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"maxRamUsage"`
	DatabaseUsage struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"databaseUsage"`
	CpuTemp struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"cpuTemp"`
	RtcVoltage struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"rtcVoltage"`
	SignalQuality struct {
		Value  string `json:"value"`
		Status string `json:"status"`
		Prompt string `json:"prompt"`
	} `json:"signalQuality"`
	IsSimCardExist struct {
		Value  string `json:"value"`
		Status string `json:"status"`
		Prompt string `json:"prompt"`
	} `json:"isSimCardExist"`
	Rssi struct {
		Value  string `json:"value"`
		Status string `json:"status"`
		Prompt string `json:"prompt"`
	} `json:"rssi"`
	IsGSMNetReg struct {
		Value  string `json:"value"`
		Status string `json:"status"`
		Prompt string `json:"prompt"`
	} `json:"isGSMNetReg"`
	Operator struct {
		Value  string `json:"value"`
		Status string `json:"status"`
		Prompt string `json:"prompt"`
	} `json:"operator"`
	Balance struct {
		Value  float64 `json:"value"`
		Status string  `json:"status"`
		Prompt string  `json:"prompt"`
	} `json:"balance"`
	Reply string `json:"Reply"`
}

func GetSysInfo() SysInfo {

	var sysInfo SysInfo
	sysInfo.Balance.Value = SMS.Balance

	if SMS.Balance < 10 {
		sysInfo.Balance.Status = "alarm"
		sysInfo.Balance.Prompt = "SIM卡账户余额不足"
	} else {
		sysInfo.Balance.Status = "normal"
		sysInfo.Balance.Prompt = "正常"
	}

	sysInfo.IsGSMNetReg.Value = fmt.Sprintf("%d", SMS.CREG)

	if SMS.CREG != 1 {
		sysInfo.IsGSMNetReg.Status = "alarm"
		sysInfo.IsGSMNetReg.Prompt = "未知状态"
		switch SMS.CREG {
		case 0:
			{
				sysInfo.IsGSMNetReg.Value = "未注册"
				break
			}
		case 1:
			{
				sysInfo.IsGSMNetReg.Value = "已注册"
				break
			}
		case 2:
			{
				sysInfo.IsGSMNetReg.Value = "未注册"
				break
			}
		case 3:
			{
				sysInfo.IsGSMNetReg.Value = "注册被拒绝"
				break
			}
		case 4:
			{
				sysInfo.IsGSMNetReg.Value = "未知"
				break
			}
		case 5:
			{
				sysInfo.IsGSMNetReg.Value = "已注册漫游"
				break
			}
		case 6:
			{
				sysInfo.IsGSMNetReg.Value = "注册本地网"
				break
			}
		case 7:
			{
				sysInfo.IsGSMNetReg.Value = "注册漫游网"
				break
			}
		case 8:
			{
				sysInfo.IsGSMNetReg.Value = "仅附着紧急承载业务"
				break
			}
		case 9:
			{
				sysInfo.IsGSMNetReg.Value = "注册归属地"
				break
			}
		case 10:
			{
				sysInfo.IsGSMNetReg.Value = "注册漫游地"
				break
			}
		case 11:
			{
				sysInfo.IsGSMNetReg.Value = "仅紧急业务可用"
				break
			}
		}
	} else {
		sysInfo.IsGSMNetReg.Status = "normal"
		sysInfo.IsGSMNetReg.Prompt = "正常"
		sysInfo.IsGSMNetReg.Value = "已注册"
	}
	sysInfo.Rssi.Value = fmt.Sprintf("%ddBm", SMS.CSQ*2-113)
	if SMS.CSQ > 15 && SMS.CSQ < 99 {
		sysInfo.Rssi.Status = "normal"
		sysInfo.Rssi.Prompt = "正常"
		sysInfo.SignalQuality.Status = "normal"
		sysInfo.SignalQuality.Prompt = "正常"
		sysInfo.SignalQuality.Value = "信号良"
	} else {
		sysInfo.Rssi.Status = "alarm"
		sysInfo.Rssi.Prompt = "信号较差"
		sysInfo.SignalQuality.Status = "alarm"
		sysInfo.SignalQuality.Prompt = "信号较差"
	}

	if SMS.ServiceCenter.Name != "" {
		sysInfo.Operator.Prompt = SMS.ServiceCenter.Name
		sysInfo.Operator.Value = SMS.ServiceCenter.Name
		sysInfo.Operator.Status = "normal"
	} else {
		sysInfo.Operator.Prompt = "未识别"
		sysInfo.Operator.Value = "未识别"
		sysInfo.Operator.Status = "alarm"
	}

	switch SMS.CPINStatus {
	case "READY":
		{
			sysInfo.IsSimCardExist.Value = "存在"
			sysInfo.IsSimCardExist.Status = "normal"
			sysInfo.IsSimCardExist.Prompt = "存在"
			break
		}
	case "SIM PIN":
		{
			sysInfo.IsSimCardExist.Value = "存在PIN码锁"
			sysInfo.IsSimCardExist.Status = "alarm"
			sysInfo.IsSimCardExist.Prompt = "存在PIN码锁"
			break
		}
	case "SIM PUK":
		{
			sysInfo.IsSimCardExist.Value = "存在PUK码锁"
			sysInfo.IsSimCardExist.Status = "alarm"
			sysInfo.IsSimCardExist.Prompt = "存在PUK码锁"
			break
		}
	case "SIM PIN2":
		{
			sysInfo.IsSimCardExist.Value = "存在PIN2码锁"
			sysInfo.IsSimCardExist.Status = "alarm"
			sysInfo.IsSimCardExist.Prompt = "存在PIN2码锁"
			break
		}
	case "SIM PUK2":
		{
			sysInfo.IsSimCardExist.Value = "存在PUK2码锁"
			sysInfo.IsSimCardExist.Status = "alarm"
			sysInfo.IsSimCardExist.Prompt = "存在PUK2码锁"
			break
		}
	case "SIM REMOVED":
		{
			sysInfo.IsSimCardExist.Value = "SIM卡未检出"
			sysInfo.IsSimCardExist.Status = "normal"
			sysInfo.IsSimCardExist.Prompt = "SIM卡未检出"
			break
		}

	}

	now := time.Now()
	sysInfo.Uptime.Value = int(now.Sub(StartTime).Seconds())
	sysInfo.Uptime.Status = "normal"
	sysInfo.Uptime.Prompt = "正常"

	return sysInfo
}

func NoticePush(c *gin.Context) {
	var note NoteData
	var rep SysInfo
	rep.Reply = "OK"
	if err := c.ShouldBindJSON(&note); err != nil {
		c.JSON(400, gin.H{"error": "Bad Request"})
		return
	}
	RegNoticePushData(note)
	c.JSON(200, rep)
}

func RegNoticePushData(note NoteData) {
	msgNum += 1
	pushdata.Lock.Lock()
	defer pushdata.Lock.Unlock()
	pushdata.NoteDatas[fmt.Sprintf("%s_%08d", strings.ToUpper(note.Type), msgNum)] = note
}

func SystemStatusSnapshot(c *gin.Context) {
	rep := GetSysInfo()
	rep.Reply = "OK"
	c.JSON(200, rep)
}

func SetSerialPort(c *gin.Context) {
	var settings []db.Setting
	db.DB.Find(&settings)
	r := make(map[string]string)
	for _, s := range settings {
		r[s.Name] = s.Value
	}
	c.JSON(200, gin.H{
		"setting": r,
		"time":    time.Now().Unix(),
		"msg":     "获取成功",
	})
}

func Sysconfig(c *gin.Context) {
	var settings []db.Setting
	db.DB.Find(&settings)
	r := make(map[string]string)
	for _, s := range settings {
		r[s.Name] = s.Value
	}
	c.JSON(200, r)
}

func SerialSetValue(c *gin.Context) {
	var s SerialSet
	var err error
	var rep SysInfo
	rep.Reply = "OK"
	if err = c.ShouldBindJSON(&s); err != nil {
		c.JSON(400, gin.H{"error": "Bad Request"})
		return
	}
	err = SetSetting("SerialController", s.SerialController)
	err = SetSetting("SerialBaudRate", s.SerialBaudRate)
	err = SetSetting("SerialDataBits", s.SerialDataBits)
	err = SetSetting("SerialStopBits", s.SerialStopBits)
	err = SetSetting("SerialParity", s.SerialParity)

	if err != nil {
		rep.Reply = "ERROR"
	}

	c.JSON(200, rep)

}

func Connect() error {
	var err error

	SerialController := GetSetting("SerialController", "")
	if SerialController == "" {
		return errors.New("Controller 为空")
	}
	SerialBaudRate := GetSetting("SerialBaudRate", "115200")
	SerialDataBits := GetSetting("SerialDataBits", "8")
	SerialStopBits := GetSetting("SerialStopBits", "1")
	SerialParity := GetSetting("SerialParity", "N")

	var params config.SerialConf
	params.Controller = SerialController
	var BaudRate int64
	BaudRate, err = strconv.ParseInt(SerialBaudRate, 10, 64)
	if err == nil {
		params.BaudRate = int(BaudRate)
	}
	var DataBits int64
	DataBits, err = strconv.ParseInt(SerialDataBits, 10, 64)
	if err == nil {
		params.DataBits = int(DataBits)
	}
	params.Parity = SerialParity

	var StopBits int64
	StopBits, err = strconv.ParseInt(SerialStopBits, 10, 64)
	if err == nil {
		params.StopBits = int(StopBits)
	}

	params.TimeOut = 500
	if SMS.Close != nil {
		SMS.Close.Close()
	}
	SMS, err = sms.SmsCreate(params)
	return err

}

func RevMessages(c *gin.Context) {
	var msgs []db.Messages
	db.DB.Where(db.Messages{Type: "rev"}).Order("create_time desc").Limit(100).Find(&msgs)
	c.JSON(200, msgs)
}

func SendMessages(c *gin.Context) {
	var msgs []db.Messages
	db.DB.Where(db.Messages{Type: "send"}).Order("create_time desc").Limit(100).Find(&msgs)
	c.JSON(200, msgs)
}

func CallList(c *gin.Context) {
	var calls []db.Call
	db.DB.Order("create_time desc").Limit(100).Find(&calls)
	c.JSON(200, calls)
}

func Restart(c *gin.Context) {
	var rep SysInfo
	rep.Reply = "OK"

	go func() {
		time.Sleep(3 * time.Second)
		cmd := exec.Command("systemctl", "restart", "smscall")
		cmd.Run()
	}()
	c.JSON(200, rep)
}

type FeiVo struct {
	FeiContent string `json:"feiContent"`
	FeiNumber  string `json:"feiNumber"`
	FeiRegText string `json:"feiRegText"`
}

func FeiSetValue(c *gin.Context) {
	var s FeiVo
	var err error
	var rep SysInfo
	rep.Reply = "OK"
	if err = c.ShouldBindJSON(&s); err != nil {
		c.JSON(400, gin.H{"error": "Bad Request"})
		return
	}
	err = SetSetting("feiContent", s.FeiContent)
	err = SetSetting("feiNumber", s.FeiNumber)
	err = SetSetting("feiRegText", s.FeiRegText)
	if err != nil {
		rep.Reply = "ERROR"
	}
	c.JSON(200, rep)
}

type MoreSet struct {
	FeiUpateCycleTime string `json:"feiUpateCycleTime"`
	FeiBalanceLow     string `json:"feiBalanceLow"`
	FeiBalanceNote    string `json:"feiBalanceNote"`
	FeiNotePhone      string `json:"feiNotePhone"`
	NoAnswerSendSms   string `json:"noAnswerSendSms"`
	PhoneTryNum       string `json:"phoneTryNum"`
}

func MoreSetValue(c *gin.Context) {
	var s MoreSet
	var err error
	var rep SysInfo
	rep.Reply = "OK"
	if err = c.ShouldBindJSON(&s); err != nil {
		c.JSON(400, gin.H{"error": "Bad Request"})
		return
	}
	err = SetSetting("feiUpateCycleTime", s.FeiUpateCycleTime)
	err = SetSetting("feiBalanceLow", s.FeiBalanceLow)
	err = SetSetting("feiBalanceNote", s.FeiBalanceNote)
	err = SetSetting("feiNotePhone", s.FeiNotePhone)
	err = SetSetting("noAnswerSendSms", s.NoAnswerSendSms)
	err = SetSetting("phoneTryNum", s.PhoneTryNum)
	if err != nil {
		rep.Reply = "ERROR"
	}
	c.JSON(200, rep)
}

type HtpPortVo struct {
	HttpPort string `json:"httpPort"`
}

func HttpPortSetValue(c *gin.Context) {
	var s HtpPortVo
	var err error
	var rep SysInfo
	rep.Reply = "OK"
	if err = c.ShouldBindJSON(&s); err != nil {
		c.JSON(400, gin.H{"error": "Bad Request"})
		return
	}
	err = SetSetting("httpPort", s.HttpPort)
	if err != nil {
		rep.Reply = "ERROR"
	}
	c.JSON(200, rep)
}

func GetValue(keyName, defaultValue string) string {
	var v db.Values
	result := db.DB.Where("key_name = ? ", keyName).First(&v)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return defaultValue
	}
	if result.Error == nil {
		return v.Value
	}
	return defaultValue
}

func SetValue(keyName, Value string) error {
	var v db.Values
	result := db.DB.Where("key_name = ? ", keyName).First(&v)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		result = db.DB.Create(db.Values{KeyName: keyName, Value: Value})
	} else {
		result = db.DB.Model(&db.Values{}).Where("key_name = ? ", keyName).Update("value", Value)
	}
	return result.Error
}

func GetSetting(keyName, defaultValue string) string {
	var v db.Setting
	result := db.DB.Where("name = ? ", keyName).First(&v)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return defaultValue
	}
	if result.Error == nil {
		return v.Value
	}
	return defaultValue
}

func SetSetting(keyName, Value string) error {
	var v db.Setting
	result := db.DB.Where("name = ? ", keyName).First(&v)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		result = db.DB.Create(db.Setting{Name: keyName, Value: Value})
	} else {
		result = db.DB.Model(&db.Setting{}).Where("name = ? ", keyName).Update("value", Value)
	}
	return result.Error
}

type sortSms []map[string]NoteData

func NoticePushService() {
	fmt.Printf("电话短信服务已启动\n")
	for {
		// 获取排序 msgId 最小的先发
		var minNum int64
		var minType string
		for k, _ := range pushdata.NoteDatas {
			a := strings.Split(k, "_")
			minType = a[0]
			no, err := strconv.ParseInt(a[1], 10, 64)
			if err == nil {
				if minNum == 0 {
					minNum = no
				} else {
					if no < minNum {
						minNum = no
					}
				}
			} else {
				fmt.Printf("错误的key舍弃\n")
				DelNoteData(k)
			}
		}
		// 拼接key获取数据准备发送
		if minNum > 0 {
			msgKey := fmt.Sprintf("%s_%08d", strings.ToUpper(minType), minNum)
			if note, ok := pushdata.NoteDatas[msgKey]; ok {
				if note.Type == "Call" {
					noAnswerSendSms := GetSetting("noAnswerSendSms", "禁用")
					if noAnswerSendSms == "启用" {
						SMS.NoAnswerSendSms = true
					} else {
						SMS.NoAnswerSendSms = false
					}
					tmp := GetSetting("phoneTryNum", "2")
					phoneTryNum, err := strconv.ParseInt(tmp, 10, 64)
					if err != nil {
						phoneTryNum = 2
					}
					var tryNum int64
					var c db.Call
					for tryNum < phoneTryNum {
						d := SMS.Call(note.To, note.Text, tryNum+1 == phoneTryNum)
						if d.Content != "" {
							c.Time = d.Time
							c.Status = d.Status
							c.To = d.To
							c.Content = d.Content
							c.CreateTime = d.CreateTime
							c.Remark = d.Remark
							db.DB.Create(c)
						}
						if c.Status == "OK" {
							break
						}
						tryNum++
						time.Sleep(3 * time.Second)
					}
				}
				if note.Type == "SMS" {
					m := SMS.SendMsg(note.To, note.Text)
					var msg db.Messages
					msg.To = m.To
					msg.Content = m.Content
					msg.Remark = m.Remark
					msg.Type = m.Type
					msg.Status = m.Status
					msg.CreateTime = m.CreateTime
					db.DB.Create(msg)
				}
				DelNoteData(msgKey)
				time.Sleep(3 * time.Second)
			} else {
				fmt.Printf("msgKey 不存在 %s \n", msgKey)
			}
		}
		time.Sleep(1 * time.Second)
	}
}

func DelNoteData(key string) {
	delete(pushdata.NoteDatas, key)
	pushdata.Lock.Lock()
	defer pushdata.Lock.Unlock()
}
