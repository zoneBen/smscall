// sms/sms.go
package sms

import (
	"SMSCall/config"
	"SMSCall/pdu"
	"SMSCall/transport"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/wxnacy/wgo/arrays"
	"golang.org/x/text/encoding/simplifiedchinese"
)

var (
	ErrTimeout       = errors.New("command timeout")
	ErrNoResponse    = errors.New("no response received")
	ErrSendFailed    = errors.New("message send failed")
	ErrReadFailed    = errors.New("failed to read message")
	ErrDeviceNotInit = errors.New("device not Initialized")
)

// Interface for testing
type Modem interface {
	Init() error
	Check() error
	GetIMEI() (string, error)
	GetCPIN() (string, error)
	GetCREG() (int, error)
	GetCSQ() (int, error)
	GetCCID() (string, error)
	GetServiceCenterNumber() (ServiceCenterInfo, error)
	SendMsg(phone, msg string) (Messages, error)
	Call(phone, msg string, isLast bool) (CallInfo, error)
	ReadMsgAll() []Message
	DelMsg(index int) error
	Close() error
}

// ServiceCenterInfo represents SMS center info
type ServiceCenterInfo struct {
	Name  string
	Phone string
}

// Message represents a received SMS
type Message struct {
	Date     time.Time
	From     string
	To       string
	Contenet string // Note: typo in "Content" kept for backward compatibility
}

// Messages is the result of sending an SMS
type Messages struct {
	CreateTime time.Time
	From       string
	To         string
	Type       string
	Content    string
	Status     string
	Remark     string
}

// CallInfo represents a call result
type CallInfo struct {
	CreateTime time.Time
	To         string
	Content    string
	Time       int
	Status     string
	Remark     string
}

// SmsDev represents the SMS modem device
type SmsDev struct {
	Transport   transport.Transport
	reader      *bufio.Reader
	readerMu    sync.Mutex             // 保护 reader 的独立锁
	conf        config.TransportConfig // 可以是串口或TCP配置
	ctx         context.Context
	cancel      context.CancelFunc
	mu          sync.Mutex
	Initialized bool

	// 其他字段：IMEI、CSQ、消息等...
	imei            string
	CREG            int
	CSQ             int
	ccid            string
	CPINStatus      string
	ServiceCenter   ServiceCenterInfo
	Balance         float64
	messages        []Message
	NoAnswerSendSms bool
}

// NewSmsDev creates a new SmsDev instance
func NewSmsDev(conf config.TransportConfig) (*SmsDev, error) {
	var trans transport.Transport
	var err error

	switch strings.ToLower(conf.Type) {
	case "serial":
		serialConf := transport.SerialConfig{
			Name:          conf.SerialName,
			Baud:          conf.SerialBaud,
			Size:          conf.SerialDataBits,
			StopBits:      float32(conf.SerialStopBits),
			Parity:        conf.SerialParity,
			ReadTimeoutMs: conf.SerialTimeoutMs,
		}
		trans, err = transport.NewSerialTransport(serialConf)
	case "tcp":
		timeout := time.Duration(conf.TCPTimeoutMs) * time.Millisecond
		trans, err = transport.NewTCPTransport(conf.TCPAddress, timeout)
	default:
		return nil, errors.New("unsupported Transport type: " + conf.Type)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create Transport: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	dev := &SmsDev{
		Transport:       trans,
		reader:          bufio.NewReader(trans),
		conf:            conf,
		ctx:             ctx,
		cancel:          cancel,
		NoAnswerSendSms: false,
	}

	// 如果是 TCP 传输，设置重连回调以重建 reader
	if tcpTrans, ok := trans.(*transport.TCPTransport); ok {
		tcpTrans.SetOnReconnect(func() {
			// 使用独立的 readerMu 锁，避免与业务锁 mu 死锁
			dev.readerMu.Lock()
			defer dev.readerMu.Unlock()
			// 重连后重建 reader，清除旧缓冲区
			dev.reader = bufio.NewReader(trans)
			log.Printf("[SmsDev] Reader rebuilt after reconnect")
			// 短暂延迟让链路稳定
			time.Sleep(100 * time.Millisecond)
		})
	}

	return dev, nil
}

// Check sends AT to verify connection
func (s *SmsDev) Check() error {
	resp, err := s.query("AT\r", 500*time.Millisecond)
	if err != nil {
		return err
	}
	if !strings.Contains(resp, "OK") {
		return errors.New("AT check failed: no OK response")
	}
	return nil
}

// query sends an AT command and waits for response
//func (s *SmsDev) query(cmd string, timeout time.Duration) (string, error) {
//	//s.mu.Lock()
//	//defer s.mu.Unlock()
//
//	if !s.Initialized {
//		return "", ErrDeviceNotInit
//	}
//
//	command := cmd + "\r"
//	fmt.Printf("SEND: %s\n", command)
//
//	if _, err := s.Transport.Write([]byte(command)); err != nil {
//		return "", fmt.Errorf("write failed: %w", err)
//	}
//
//	var buf bytes.Buffer
//	startTime := time.Now()
//	deadline := startTime.Add(timeout)
//
//	// 特殊命令处理
//	var expectPrompt bool
//	if strings.HasPrefix(cmd, "AT+CMGS=") || strings.HasPrefix(cmd, "AT+CMSS=") {
//		expectPrompt = true // 等待 ">" 提示符
//	}
//
//	for time.Now().Before(deadline) {
//		// 设置单次读取超时（非阻塞）
//		_ = s.Transport.SetReadTimeout(100 * time.Millisecond) // 尽量设置，失败也无所谓
//
//		b, err := s.reader.ReadByte()
//		if err != nil {
//			if errors.Is(err, io.EOF) {
//				continue
//			}
//			// 仅记录，不立即返回
//			if time.Since(startTime) > 300*time.Millisecond {
//				break // 已发送一段时间，可认为失败
//			}
//			continue
//		}
//
//		buf.WriteByte(b)
//		combined := buf.String()
//
//		// 1. 检查是否有 "OK" 或 "ERROR"
//		if strings.Contains(combined, "OK") {
//			fmt.Printf("REV: %q\n", combined)
//			fmt.Printf("HEX: %02X\n", combined)
//			return combined, nil
//		}
//		if strings.Contains(combined, "ERROR") {
//			fmt.Printf("REV: %q\n", combined)
//			return combined, errors.New("AT command error: " + extractError(combined))
//		}
//
//		// 2. 特殊命令：等待 ">" 提示符
//		if expectPrompt && strings.Contains(combined, "> ") {
//			fmt.Printf("REV: %q (Prompt received)\n", combined)
//			return combined, nil
//		}
//
//		// 3. 检查是否收到最终响应（如 "+CMGS: 123"）
//		if hasFinalResponse(combined) {
//			fmt.Printf("REV: %q (Final response)\n", combined)
//			return combined, nil
//		}
//
//		// 4. 检查是否收到 CMS ERROR
//		if strings.Contains(combined, "+CMS ERROR") {
//			fmt.Printf("REV: %q\n", combined)
//			return combined, errors.New("CMS ERROR")
//		}
//		if strings.Contains(combined, "+CME ERROR") {
//			fmt.Printf("REV: %q\n", combined)
//			return combined, errors.New("CME ERROR")
//		}
//
//		// 5. 防止无限等待：如果收到换行后长时间无数据，且已有内容，可返回
//		//if strings.HasSuffix(combined, "\r\n") || strings.HasSuffix(combined, "\n") {
//		//	// 小等待后判断是否结束
//		//	time.Sleep(200 * time.Millisecond)
//		//	if s.reader.Buffered() == 0 {
//		//		if len(strings.TrimSpace(combined)) > 0 {
//		//			fmt.Printf("REV: %q (No more data)\n", combined)
//		//			return combined, nil
//		//		}
//		//	}
//		//}
//	}
//
//	// 超时兜底
//	response := buf.String()
//	if response == "" {
//		return "", ErrTimeout
//	}
//
//	// 有响应但无 OK → 可能是中间响应
//	fmt.Printf("REV: %q (Timeout, but got partial response)\n", response)
//	return response, nil
//}

func (s *SmsDev) query(cmd string, timeout time.Duration) (string, error) {
	//s.mu.Lock()
	//defer s.mu.Unlock()
	command := cmd
	begin := time.Now()
	defer func() {
		fmt.Printf("%s 消耗了 %d ms\n", command, time.Now().Sub(begin).Milliseconds())
	}()
	if !s.Initialized {
		return "", ErrDeviceNotInit
	}

	fmt.Printf("SEND: %s\n", command)

	if _, err := s.Transport.Write([]byte(command)); err != nil {
		return "", fmt.Errorf("write failed: %w", err)
	}
	//time.Sleep(10 * time.Millisecond)
	var buf bytes.Buffer
	deadline := time.Now().Add(timeout)
	lastActivity := time.Now()

	for time.Now().Before(deadline) {
		// 尝试设置读取超时（失败也无所谓）
		_ = s.Transport.SetReadTimeout(500 * time.Millisecond)
		var readBuf = make([]byte, 1024)

		// 使用 readerMu 保护，获取最新的 reader
		s.readerMu.Lock()
		reader := s.reader
		s.readerMu.Unlock()

		n, err := reader.Read(readBuf)
		now := time.Now()

		if err != nil {
			// 仅当静默超时（50ms）触发时，才认为响应结束
			if now.Sub(lastActivity) >= 100*time.Millisecond {
				fmt.Printf("超时退出接收")
				break
			}
			continue
		}

		// 有新数据到达
		buf.Write(readBuf[:n])
		lastActivity = now

		// 实时检查是否包含终止关键词（可选优化）
		combined := buf.String()
		if hasTerminationSignal(combined) {
			break
		}

		// 防止无限等待：如果已收到 `\r\n` 且缓冲区为空，可提前结束
		//if (strings.HasSuffix(combined, "\r\n") || strings.HasSuffix(combined, "\n")) &&
		//	s.reader.Buffered() == 0 {
		//	time.Sleep(10 * time.Millisecond)
		//	if s.reader.Buffered() == 0 {
		//		break
		//	}
		//}
	}

	response := buf.String()
	if response == "" {
		return "", ErrNoResponse
	}

	// 日志输出
	fmt.Printf("REV: %q\n", response)
	if len(response) > 0 {
		fmt.Printf("HEX: %02X\n", []byte(response))
	}

	return response, nil
}

// 是否出现可提前终止的信号
func hasTerminationSignal(s string) bool {
	return strings.Contains(s, "OK") ||
		strings.Contains(s, "ERROR") ||
		strings.Contains(s, "+CMS ERROR") ||
		strings.Contains(s, "+CME ERROR") ||
		strings.Contains(s, "> ") || // 如 AT+CMGS 提示符
		hasFinalResponse(s) // 如 +CMGS: 123
}

// 判断是否为最终响应（如 +CMGS: 123）
var finalResponsePatterns = []*regexp.Regexp{
	regexp.MustCompile(`\+CMGS:`),
	regexp.MustCompile(`\+CMSS:`),
	regexp.MustCompile(`\+CMTI:`),
	regexp.MustCompile(`\+CUSD:`),
	regexp.MustCompile(`\+CLCC:`),
}

func hasFinalResponse(s string) bool {
	for _, re := range finalResponsePatterns {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}
func extractError(s string) string {
	re := regexp.MustCompile(`ERROR\s*:\s*(\d+)`)
	match := re.FindStringSubmatch(s)
	if len(match) > 1 {
		return match[1]
	}
	return "unknown"
}

// EnvironmentInit sets up the modem environment
func (s *SmsDev) EnvironmentInit() error {
	var err error
	s.Initialized = true
	s.imei, err = s.GetIMEI()
	if err != nil {
		return err
	}

	time.Sleep(time.Second)
	s.CREG, err = s.GetCREG()
	if err != nil {
		return err
	}

	time.Sleep(time.Second)
	s.CSQ, err = s.GetCSQ()
	if err != nil {
		return err
	}

	time.Sleep(time.Second)
	s.ccid, err = s.GetCCID()
	if err != nil {
		return err
	}

	time.Sleep(time.Second)
	s.ServiceCenter, _ = s.GetServiceCenterNumber()

	time.Sleep(time.Second)
	s.CPINStatus, err = s.GetCPIN()
	if err != nil {
		return err
	}

	// Set text mode to UCS2 and PDU mode
	//_, _ = s.query("AT+CMGF=0", 1*time.Second)
	//_, _ = s.query("AT+CSCS=\"UCS2\"", 1*time.Second)
	//_, _ = s.query("AT+CSCA?", 1*time.Second)

	return nil
}

// GetIMEI gets device IMEI
func (s *SmsDev) GetIMEI() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, err := s.query("AT+CGSN\r", 1*time.Second)
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`(\d{15})`)
	match := re.FindStringSubmatch(resp)
	if len(match) > 1 {
		return match[1], nil
	}
	return "", errors.New("IMEI not found")
}

// GetCPIN gets SIM card status
func (s *SmsDev) GetCPIN() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, err := s.query("AT+CPIN?\r", 1*time.Second)
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`\+CPIN: (\w+)`)
	match := re.FindStringSubmatch(resp)
	if len(match) > 1 {
		return match[1], nil
	}
	return "", errors.New("CPIN status not found")
}

// GetCREG gets network registration status
func (s *SmsDev) GetCREG() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, err := s.query("AT+CREG?\r", 1*time.Second)
	if err != nil {
		return -1, err
	}
	re := regexp.MustCompile(`\+CREG: \d,(\d)`)
	match := re.FindStringSubmatch(resp)
	if len(match) > 1 {
		n, _ := strconv.Atoi(match[1])
		return n, nil
	}
	return -1, errors.New("CREG not found")
}

// GetCSQ gets signal quality
func (s *SmsDev) GetCSQ() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, err := s.query("AT+CSQ\r", 1*time.Second)
	if err != nil {
		return 0, err
	}
	re := regexp.MustCompile(`\+CSQ: (\d+),`)
	match := re.FindStringSubmatch(resp)
	if len(match) > 1 {
		n, _ := strconv.Atoi(match[1])
		return n, nil
	}
	return 0, errors.New("CSQ not found")
}

// GetCCID gets SIM card ID
func (s *SmsDev) GetCCID() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, err := s.query("AT+CCID\r", 1*time.Second)
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`\+CCID([^\d]+)(\d+)`)
	match := re.FindStringSubmatch(resp)
	if len(match) > 1 {
		return match[1], nil
	}
	return "", errors.New("CCID not found")
}

// GetServiceCenterNumber returns service center info based on operator
func (s *SmsDev) GetServiceCenterNumber() (ServiceCenterInfo, error) {
	operator, err := s.getOperator()
	if err != nil {
		return ServiceCenterInfo{}, err
	}

	switch {
	case strings.Contains(operator, "CHN-UNICOM"):
		return ServiceCenterInfo{Name: "中国联通", Phone: "10010"}, nil
	case strings.Contains(operator, "CHN-MOBILE"):
		return ServiceCenterInfo{Name: "中国移动", Phone: "10086"}, nil
	case strings.Contains(operator, "CHN-TELECOM"):
		return ServiceCenterInfo{Name: "中国电信", Phone: "10000"}, nil
	default:
		name, phone := getOperatorName(operator)
		return ServiceCenterInfo{Name: name, Phone: phone}, nil
	}
}

func getOperatorName(mccmnc string) (string, string) {
	switch mccmnc {
	case "46000", "46002", "46004", "46007":
		return "中国移动", "10086"
	case "46001", "46006", "46009":
		return "中国联通", "10010"
	case "46003", "46005", "46011":
		return "中国电信", "10000"
	default:
		return "未知运营商", ""
	}
}

func (s *SmsDev) getOperator() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, err := s.query("AT+COPS?\r", 1*time.Second)
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`"([^"]+)"`)
	match := re.FindStringSubmatch(resp)
	if len(match) > 1 {
		return match[1], nil
	}
	return "", errors.New("operator not found")
}

// SendMsg sends an SMS
func (s *SmsDev) SendMsg(phone, msg string) (Messages, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.Initialized {
		return Messages{}, ErrDeviceNotInit
	}

	var result Messages
	result.CreateTime = time.Now()
	result.To = phone
	result.Content = msg
	result.Type = "send"

	// Normalize phone number
	phone = normalizePhone(phone)

	sms := pdu.Encode{
		Ucs2:                true,
		Address:             phone,
		Message:             msg,
		StatusReportRequest: true,
	}

	pduCoder := pdu.New()
	defer pduCoder.Done()

	encoded, err := pduCoder.Encoder(sms)
	if err != nil {
		result.Status = "ERROR"
		result.Remark = "PDU encode failed: " + err.Error()
		return result, err
	}

	successCount := 0
	for _, at := range encoded {
		lines := strings.Split(strings.TrimSpace(at), "\n")
		for _, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			resp, err := s.query(line, 1*time.Second)
			if err != nil {
				continue
			}
			if strings.Contains(resp, "ERROR") {
				continue
			}
			time.Sleep(500 * time.Millisecond)
		}
		time.Sleep(1000 * time.Millisecond)
		// Send Ctrl+Z
		resp, err := s.query(string(0x1A), 500*time.Millisecond)
		if err == nil && strings.Contains(resp, "OK") {
			successCount++
		}
		time.Sleep(1 * time.Second)
	}

	if successCount == len(encoded) {
		result.Status = "OK"
		result.Remark = "发送成功"
	} else {
		result.Status = "ERROR"
		result.Remark = fmt.Sprintf("发送失败: %d/%d 成功", successCount, len(encoded))
	}

	return result, nil
}

// normalizePhone normalizes phone number to international format
func normalizePhone(phone string) string {
	known := []string{"10010", "10000", "10086"}
	if arrays.ContainsString(known, phone) != -1 || strings.HasSuffix(phone, "+86") {
		return phone
	}
	if len(phone) == 11 && phone[0] == '1' {
		return "+86" + phone
	}
	return phone
}

// ReadMsg reads a message by index
func (s *SmsDev) ReadMsg(index int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, err := s.query(fmt.Sprintf("AT+CMGR=%d\r", index), 1000*time.Millisecond)
	if err != nil {
		return "", err
	}
	if strings.Contains(resp, "ERROR") {
		return "", ErrReadFailed
	}
	re := regexp.MustCompile(`\+CMGR:.*\r\n[0-9A-Z]+\r`)
	match := re.FindString(resp)
	if match == "" {
		return "", ErrReadFailed
	}
	return match, nil
}

func messageReceiver(msg pdu.Message) {
	var out *bytes.Buffer

	out = &bytes.Buffer{}
	defer log.Println(out)

	fmt.Fprintln(out, "New message found")
	//if msg.Error() != nil {
	//	fmt.Fprintf(out, " * Type: %s\n", msg.Type())
	//	fmt.Fprintf(out, " * Message error: %s\n", msg.Error())
	//	return
	//}

	fmt.Fprintf(out, " * SMSC: %s", msg.ServiceCentreAddress())
	if msg.Type() == pdu.TypeSmsStatusReport {
		fmt.Fprintf(out, " (status report: [%s] %s)", msg.DischargeTime(), msg.ReportStatus())
	}
	fmt.Fprintln(out, "")

	fmt.Fprintf(out, " * From: %s\n", msg.OriginatingAddress())
	fmt.Fprintf(out, " * Type: %s\n", msg.Type())
	fmt.Fprintf(out, " * SMS (%d): %s\n", msg.DataParts(), msg.Data())
}

// ReadMsgAll reads all messages and parses them
func (s *SmsDev) ReadMsgAll() []Message {
	var messages []Message
	pduCoder := pdu.New().Decoder(func(msg pdu.Message) {
		var m Message
		m.Date = msg.ServiceCentreTime()
		m.From = msg.OriginatingAddress()
		m.Contenet = msg.Data()
		m.To = msg.ServiceCentreAddress()
		fmt.Printf(msg.Data())
		// Balance extraction
		if m.From == s.ServiceCenter.Phone {
			re := regexp.MustCompile(`余额([0-9\.]+)元`)
			if match := re.FindStringSubmatch(m.Contenet); len(match) == 2 {
				if balance, err := strconv.ParseFloat(match[1], 64); err == nil {
					s.Balance = balance
				}
			}
		}
		messages = append(messages, m)
	})
	//pduCoder := pdu.New().Decoder(messageReceiver)
	for i := 1; ; i++ {
		raw, err := s.ReadMsg(i)
		if err != nil {
			fmt.Printf("ReadMsg index %d failed: %v\n", i, err)
			break
		}
		fmt.Printf("Raw PDU Response [%d]: %q\n", i, raw)

		n, err := pduCoder.Writer().Write([]byte(strings.TrimSpace(raw)))
		if err != nil {
			fmt.Printf("PDU Write failed for index %d: %v, written %d bytes\n", i, err, n)
		}
		//time.Sleep(time.Second)
	}
	pduCoder.Done()
	s.messages = messages
	return messages
}

// DelMsg deletes a message by index
func (s *SmsDev) DelMsg(index int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.query(fmt.Sprintf("AT+CMGD=%d\r", index), 1*time.Second)
	return err
}

// DelMsgAll deletes all messages
func (s *SmsDev) DelMsgAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.query("AT+CMGD=1,4\r", 1*time.Second)
	return err
}

// Call makes a voice call and plays TTS
func (s *SmsDev) Call(phone, msg string, isLast bool) CallInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	var result CallInfo
	result.CreateTime = time.Now()
	result.To = phone
	result.Content = msg

	// Hang up any existing call
	_, _ = s.query("AT+CHUP\r", 500*time.Millisecond)
	time.Sleep(1 * time.Second)

	// Dial
	_, _ = s.query("ATD"+phone+";\r", 1*time.Second)
	fmt.Printf("拨号成功: %s\n", phone)
	time.Sleep(2 * time.Second)

	var answered bool
	for i := 0; i < 10; i++ {
		resp, _ := s.query("AT+CLCC\r", 500*time.Millisecond)

		if strings.Contains(resp, fmt.Sprintf(",0,0,0,\"%s\"", phone)) {
			fmt.Printf("已接听，准备播报语音: %s\n", msg)
			answered = true
			break
		}

		if strings.Contains(resp, fmt.Sprintf(",3,0,0,\"%s\"", phone)) {
			fmt.Println("等待接听...")
		}

		time.Sleep(1 * time.Second)
	}

	if answered {
		time.Sleep(1 * time.Second)
		gbkEncoder := simplifiedchinese.GBK.NewEncoder()
		gbkBytes, err := gbkEncoder.Bytes([]byte(msg))
		if err != nil {
			result.Remark = "TTS encoding failed"
		} else {
			_, _ = s.query(fmt.Sprintf("AT+QWTTS=1,1,2,\"%s %s\"\r", gbkBytes, gbkBytes), 100*time.Millisecond)
		}

		duration := CountMsg(msg)/2 + 5
		result.Time = duration + 2
		result.Status = "OK"
		result.Remark = "已接通"
		time.Sleep(time.Duration(duration) * time.Second)
	} else {
		result.Status = "ERROR"
		result.Remark = "未接通"
	}

	// Hang up
	_, _ = s.query("AT+CHUP\r", 500*time.Millisecond)
	fmt.Println("已挂断")

	// Send fallback SMS if not answered
	if !answered && s.NoAnswerSendSms && isLast {
		time.Sleep(5 * time.Second)
		_, _ = s.SendMsg(phone, msg)
		result.Remark = "未接听，短信已转发"
	}

	time.Sleep(500 * time.Millisecond)
	return result
}

// SetNoAnswerSendSms enables fallback SMS on no answer
func (s *SmsDev) SetNoAnswerSendSms(enable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.NoAnswerSendSms = enable
}

// Close closes the serial port
func (s *SmsDev) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cancel != nil {
		s.cancel()
	}
	if s.Transport != nil {
		return s.Transport.Close()
	}
	return nil
}

func (s *SmsDev) Init() interface{} {
	err := s.EnvironmentInit()
	s.ReadMsgAll()
	if err != nil {
		return nil
	}
	return nil
}

// CountMsg counts Chinese characters and alphanumeric
func CountMsg(msg string) int {
	var count int
	for _, r := range msg {
		if unicode.Is(unicode.Han, r) {
			count++
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			count++
		}
	}
	return count
}
