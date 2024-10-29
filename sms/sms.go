package sms

import (
	"SMSCall/config"
	"SMSCall/pdu"
	"bytes"
	"errors"
	"fmt"
	"github.com/tarm/serial"
	"github.com/wxnacy/wgo/arrays"
	"golang.org/x/text/encoding/simplifiedchinese"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type SmsDev struct {
	Read            io.Reader
	Write           io.Writer
	Close           io.Closer
	Conf            config.SerialConf
	Connected       bool
	message         string
	IMEI            string
	CSQ             int
	CCID            string
	CREG            int
	CPINStatus      string
	SerialPort      io.ReadWriteCloser
	Balance         float64
	ServiceCenter   ServiceCenterInfo
	Lock            sync.Mutex
	NoAnswerSendSms bool
	Messages        []Message
}

type ServiceCenterInfo struct {
	Name  string
	Phone string
}

func (s *SmsDev) Error() string {
	return s.message
}

func (s *SmsDev) Init() error {
	var err error
	options := &serial.Config{
		Name:        s.Conf.Controller,
		Baud:        s.Conf.BaudRate,
		Size:        byte(s.Conf.DataBits),
		StopBits:    serial.StopBits(s.Conf.StopBits),
		ReadTimeout: time.Duration(s.Conf.TimeOut) * time.Millisecond,
	}
	s.SerialPort, err = serial.OpenPort(options)
	s.Write = s.SerialPort
	s.Close = s.SerialPort
	s.Read = s.SerialPort
	s.Connected = true
	if err == nil {
		err = s.Check()
		if err == nil {
			s.EnvironmentInit()
		} else {
			fmt.Println("通讯异常 Init")
		}
	}
	return err
}

func (s *SmsDev) Check() error {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte("AT\r"))
	s.Lock.Unlock()
	if strings.Contains(string(revbuf), "OK") {
		return nil
	}
	return errors.New("通讯异常 Check")
}

func (s *SmsDev) Query(cmd []byte) ([]byte, error) {
	return s.QueryWithWaitTime(cmd, 50)
}
func (s *SmsDev) QueryWithWaitTime(cmd []byte, timeWaite int) ([]byte, error) {
	fmt.Printf("send: %s\n", cmd)
	var buf bytes.Buffer
	var out []byte
	_, err := s.Write.Write(cmd)
	time.Sleep(time.Duration(timeWaite) * time.Millisecond)
	if err != nil {
		fmt.Printf("写入数据失败 %s \n", cmd)
		return out, err
	}
	var readTime int
	for {
		revBuf := make([]byte, 1024)
		n, err2 := s.Read.Read(revBuf)
		if err2 == nil {
			if n > 0 {
				buf.Write(revBuf[:n])
				if revBuf[n] == 0x0A || revBuf[n] == 0x0D {
					if strings.Contains(buf.String(), "OK") || strings.Contains(buf.String(), "ERROR") {
						break
					}
				}
			}
		} else {
			if errors.Is(err2, io.EOF) {
				break
			}
		}
		if readTime > 5 {
			break
		}
		readTime++
		time.Sleep(100 * time.Millisecond)
	}

	fmt.Printf("rev: %s\n", buf.Bytes())
	fmt.Printf("rev: %02X\n", buf.Bytes())
	return buf.Bytes(), nil
}

func (s *SmsDev) GetOperator() string {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte("AT+COPS?\r"))
	s.Lock.Unlock()
	result := regexp.MustCompile(`\+COPS: \d,\d,"(.*?)",\d`).FindStringSubmatch(string(revbuf))
	if len(result) == 2 {
		return result[1]
	}
	return ""
}

func (s *SmsDev) GetServiceCenterNumber() ServiceCenterInfo {
	var ser ServiceCenterInfo
	if strings.Contains(s.GetOperator(), "CHN-UNICOM") {
		ser.Name = "中国联通"
		ser.Phone = "10010"
	}
	return ser
}

func (s *SmsDev) GetIMEI() string {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte("AT+CGSN\r"))
	s.Lock.Unlock()
	result := regexp.MustCompile(`(\d{15})\r`).FindStringSubmatch(string(revbuf))
	if len(result) == 2 {
		return result[1]
	}
	return ""
}

func (s *SmsDev) GetCPIN() string {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte("AT+CPIN?\r"))
	s.Lock.Unlock()
	result := regexp.MustCompile(`\+CPIN: (.*?)\r`).FindStringSubmatch(string(revbuf))

	if len(result) == 2 {

		//READY ME不再需要提供密码
		//SIM PIN ME等待提供SIM卡的PIN码
		//SIM PUK ME等待提供SIM卡的PUK码
		//SIM PIN2 ME等待提供SIM卡的PIN2码
		//SIM PUK2 ME等待提供SIM卡的PUK2码
		//SIM REMOVED SIM卡未检出

		return result[1]
	}

	return ""
}

func (s *SmsDev) GetCREG() int {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte("AT+CREG?\r"))
	s.Lock.Unlock()
	result := regexp.MustCompile(`\+CREG: 0,(\d)\r`).FindStringSubmatch(string(revbuf))

	if len(result) == 2 {
		//0 未注册；ME 当前没有搜索要注册业务的新运营商
		//1 已注册，本地网
		//2 未注册，但 ME 正在搜索要注册业务的新运营商
		//3 注册被拒绝
		//4 未知
		//5 已注册，漫游
		//6 注册本地网，SMS-only (仅当<AcT>= E-UTRAN时可能)
		//7 注册漫游网，SMS-only (仅当<AcT>= E-UTRAN时可能)
		//8 仅附着紧急承载业务(不支持)
		//9 注册归属地"CSFB not preferred"业务（仅当<AcT>= E-UTRAN时可能）
		//10 注册漫游地"CSFB not preferred"业务（仅当<AcT>= E-UTRAN时可能）
		//11 仅紧急业务可用
		creg, err := strconv.ParseInt(result[1], 10, 64)
		if err == nil {
			return int(creg)
		}
	}
	return -1
}

func (s *SmsDev) GetCSQ() int {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte("AT+CSQ\r"))
	s.Lock.Unlock()
	result := regexp.MustCompile(`\+CSQ: (\d+),\d+\r`).FindStringSubmatch(string(revbuf))
	if len(result) == 2 {
		//0 未注册；ME 当前没有搜索要注册业务的新运营商
		//1 已注册，本地网
		//2 未注册，但 ME 正在搜索要注册业务的新运营商
		//3 注册被拒绝
		//4 未知
		//5 已注册，漫游
		//6 注册本地网，SMS-only (仅当<AcT>= E-UTRAN时可能)
		//7 注册漫游网，SMS-only (仅当<AcT>= E-UTRAN时可能)
		//8 仅附着紧急承载业务(不支持)
		//9 注册归属地"CSFB not preferred"业务（仅当<AcT>= E-UTRAN时可能）
		//10 注册漫游地"CSFB not preferred"业务（仅当<AcT>= E-UTRAN时可能）
		//11 仅紧急业务可用
		csq, err := strconv.ParseInt(result[1], 10, 64)
		if err == nil {
			return int(csq)
		}
	}
	return 0
}

func (s *SmsDev) GetCCID() string {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte("AT+CCID\r"))
	s.Lock.Unlock()
	result := regexp.MustCompile(`\+CCID: (\d+)\r`).FindStringSubmatch(string(revbuf))
	if len(result) == 2 {
		return result[1]
	}
	return ""
}

func (s *SmsDev) EnvironmentInit() error {
	s.IMEI = s.GetIMEI()
	time.Sleep(1 * time.Second)
	s.CREG = s.GetCREG()
	time.Sleep(1 * time.Second)
	s.CSQ = s.GetCSQ()
	time.Sleep(1 * time.Second)
	s.CCID = s.GetCCID()
	time.Sleep(1 * time.Second)
	s.ServiceCenter = s.GetServiceCenterNumber()
	time.Sleep(1 * time.Second)
	s.CPINStatus = s.GetCPIN()
	time.Sleep(1 * time.Second)
	//s.ReadMsgAll()
	time.Sleep(1 * time.Second)
	s.Lock.Lock()
	s.Query([]byte("AT+CMGF=0\r\n"))
	s.Query([]byte("AT+CSCS=\"UCS2\"\r"))
	s.Query([]byte("AT+CSCA?"))
	s.Lock.Unlock()
	time.Sleep(1 * time.Second)
	return nil
}

func SmsCreate(conf config.SerialConf) (SmsDev, error) {
	var dev SmsDev
	var err error
	dev.Conf = conf
	err = dev.Init()
	return dev, err
}

type Messages struct {
	CreateTime time.Time
	From       string
	To         string
	Type       string
	Content    string
	Status     string
	Remark     string
}

func (s *SmsDev) SendMsg(phone, msg string) Messages {
	s.Lock.Lock()
	defer func() {
		s.Lock.Unlock()
	}()
	var m Messages
	m.CreateTime = time.Now()
	m.To = phone
	m.Content = msg
	m.Type = "send"

	a := []string{"10010", "10000", "10086"}
	if arrays.ContainsString(a, phone) == -1 && !strings.HasSuffix(phone, "+86") {
		if len(phone) == 11 {
			phone = "+86" + phone
		}
	}
	sms := pdu.Encode{
		Sca:                 "", // Tele2
		Ucs2:                true,
		Flash:               false,
		Address:             phone,
		Message:             msg,
		StatusReportRequest: true,
	}
	var revBuf []byte
	pduCoder := pdu.New()
	defer pduCoder.Done()
	enc, _ := pduCoder.Encoder(sms)
	var sendOkNum int
	for _, at := range enc {
		patams := strings.Split(at, "\n")
		if len(patams) > 1 {
			revBuf, _ = s.Query([]byte(fmt.Sprintf("%s\n", patams[0])))
			revBuf, _ = s.Query([]byte(patams[1]))
			revBuf, _ = s.QueryWithWaitTime([]byte{0x1A}, 500)
			if bytes.Contains(revBuf, []byte("OK")) {
				sendOkNum++
			}
		}
		time.Sleep(1 * time.Second)
	}

	fmt.Printf("发送成功%d总数量%d\n", sendOkNum, len(enc))
	if sendOkNum != len(enc) {
		m.Status = "ERROR"
		m.Remark = "发送失败"
	} else {
		m.Status = "OK"
		m.Remark = "发送成功"
	}

	return m
}

func (s *SmsDev) ReadMsg(index int) (string, error) {
	s.Lock.Lock()
	revbuf, _ := s.QueryWithWaitTime([]byte(fmt.Sprintf("AT+CMGR=%d\r", index)), 500)
	s.Lock.Unlock()
	result := regexp.MustCompile(`\+CMGR: \d*,\d*,\d*\r\n[0-9A-Z]+\r`).FindStringSubmatch(string(revbuf))
	if len(result) == 1 {
		msg := result[0]
		return msg, nil
	}
	return "", errors.New("暂无信息")
}

func (s *SmsDev) ReadMsgAll() {
	var pduCoder pdu.Interface
	pduCoder = pdu.New().Decoder(s.messageReceiver)
	defer pduCoder.Done()
	var i int
	var msgs []Message
	s.Messages = msgs
	for {
		i++
		msg, err := s.ReadMsg(i)
		if err != nil {
			break
		} else {
			pduCoder.Writer().Write([]byte(msg[:len(msg)-1]))
		}
	}
}
func (s *SmsDev) DelMsg(index int) error {
	s.Lock.Lock()
	revbuf, _ := s.Query([]byte(fmt.Sprintf("AT+CMGR=%d\r", index)))
	s.Lock.Unlock()
	if strings.Contains(string(revbuf), "OK") {
		return nil
	}
	return errors.New("删除失败")
}

func (s *SmsDev) DelMsgAll() error {
	s.Lock.Lock()
	revbuf, _ := s.Write.Write([]byte("AT+CMGR=1,4\r"))
	s.Lock.Unlock()
	if strings.Contains(string(revbuf), "OK") {
		return nil
	}
	return errors.New("删除失败")
}

type Message struct {
	Date     time.Time
	From     string
	To       string
	Contenet string
}

func (s *SmsDev) messageReceiver(msg pdu.Message) {
	var out string
	out += "New message found\n"
	if msg.Error() != nil {
		out += "Message error\n"
		out += msg.Error().Error() + "\n"
		//return
	}

	out += " SMSC:"
	out += msg.ServiceCentreAddress()
	if msg.Type() == pdu.TypeSmsStatusReport {
		out += " (status report: ["
		out += msg.DischargeTime().String()
		out += "] '"
		out += msg.ReportStatus().String()
		out += "')"
	}
	out += "\n"
	out += " Date:" + msg.ServiceCentreTime().String()
	out += "\n"
	out += " From:"
	out += msg.OriginatingAddress() + "\n"
	out += " SMS ("
	out += fmt.Sprintf("%d", msg.DataParts())
	out += "):"
	out += msg.Data() + "\n"
	if msg.OriginatingAddress() == s.ServiceCenter.Phone {
		result := regexp.MustCompile(`余额([0-9\.]*?)元`).FindStringSubmatch(msg.Data())
		if len(result) == 2 {
			s.Balance, _ = strconv.ParseFloat(result[1], 64)
		}
	}
	var m Message
	m.Date = msg.ServiceCentreTime()
	m.From = msg.OriginatingAddress()
	m.Contenet = msg.Data()
	m.To = msg.ServiceCentreAddress()
	s.Messages = append(s.Messages, m)
}

type CallInfo struct {
	CreateTime time.Time
	To         string
	Content    string
	Time       int
	Status     string
	Remark     string
}

func (s *SmsDev) Call(phone, msg string, isLast bool) CallInfo {
	s.Lock.Lock()
	var r CallInfo
	r.To = phone
	r.Content = msg
	r.CreateTime = time.Now()
	var answered bool
	_, err := s.QueryWithWaitTime([]byte("AT+CHUP\r"), 500)
	if err != nil {
		return CallInfo{}
	}
	time.Sleep(1 * time.Second)
	revbuf, _ := s.Query([]byte(fmt.Sprintf("ATD%s;\r\n", phone)))
	fmt.Printf("拨号成功: %s\n", phone)
	time.Sleep(2 * time.Second)
	var dIndex int
	for {

		revbuf, _ = s.QueryWithWaitTime([]byte("AT+CLCC\r\n"), 500)
		if len(string(revbuf)) < 11 && dIndex > 1 {
			fmt.Println("未知响应退出等待...")
			break
		}

		checkStr := fmt.Sprintf(",0,0,0,\"%s\"", phone)

		if strings.Contains(string(revbuf), checkStr) {
			fmt.Printf("已接听准备播报语音: %s\n", msg)
			answered = true
			break
		} else {
			fmt.Println("等待接听....")
		}

		if !strings.Contains(string(revbuf), "+CLCC:") && len(revbuf) == 14 && dIndex > 5 {
			fmt.Println("已超时...")
			break
		}

		hupCheckStr := fmt.Sprintf(",3,0,0,\"%s\"", phone)
		if strings.Contains(string(revbuf), hupCheckStr) {
			fmt.Printf("已连接等待接听: %s\n", msg)
		}

		time.Sleep(1000 * time.Millisecond)
		dIndex++
		if dIndex > 10 {
			break
		}
	}
	if answered {
		// 休眠1秒等待接听
		time.Sleep(1 * time.Second)
		// 播报的信息
		bbmsg := msg
		gbkEncoder := simplifiedchinese.GBK.NewEncoder()
		gbkBytes, err := gbkEncoder.Bytes([]byte(bbmsg))
		revbuf, err = s.Query([]byte(fmt.Sprintf("AT+QWTTS=1,1,2,\"%s\"\r", gbkBytes)))
		time.Sleep(10 * time.Millisecond)
		if err == nil {
			fmt.Println(string(revbuf))
		} else {
			fmt.Println(err)
		}
		xm := CountMsg(bbmsg)/3 + 5
		r.Time = xm + 2
		r.Status = "OK"
		r.Remark = "已接通"
		fmt.Printf("文字 %d 个 休眠 %d 秒 \n", CountMsg(bbmsg), xm)
		time.Sleep(time.Duration(xm) * time.Second)
	} else {
		r.Time = 0
		r.Status = "ERROR"
		r.Remark = "未接通"
	}
	s.Query([]byte("AT+CHUP\r"))
	s.Lock.Unlock()
	fmt.Println("已挂断")
	if !answered {
		if s.NoAnswerSendSms && isLast {
			// 未接听补发短信
			time.Sleep(5 * time.Second)
			s.SendMsg(phone, msg)
			r.Remark = "未接听,短信已转发"
		}
	}
	time.Sleep(500 * time.Millisecond)
	return r
}

func CountMsg(msg string) int {
	chineseCount := 0
	letterDigitCount := 0
	for _, char := range msg {
		if unicode.Is(unicode.Han, char) {
			chineseCount++
		} else if unicode.IsLetter(char) || unicode.IsDigit(char) {
			letterDigitCount++
		}
	}
	return chineseCount + letterDigitCount
}
