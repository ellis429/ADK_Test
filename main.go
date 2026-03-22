package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

func main() {
	// 載入 .env 檔案到環境變數（若檔案不存在則略過）
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️  未找到 .env 檔案，將使用現有環境變數")
	}

	ctx := context.Background()

	// 1. 初始化 Gemini 模型 🧠
	// 使用 genai.ClientConfig 確保型別正確
	fmt.Printf("api key:%s\n", os.Getenv("GOOGLE_API_KEY"))
	model, err := gemini.NewModel(ctx, "gemini-3.1-flash-lite-preview", &genai.ClientConfig{
		APIKey: os.Getenv("GOOGLE_API_KEY"),
	})
	if err != nil {
		log.Fatalf("無法建立模型: %v", err)
	}

	// 2. 定義 SRE 助手 Agent 🤖
	// 設定專屬指令，讓它聚焦於資源使用率
	myAgent, err := llmagent.New(llmagent.Config{
		Name:  "SRE_Helper",
		Model: model,
		Instruction: "你是一位資深的 SRE 工程師。在診斷問題時，請優先分析節點與 Pod 的資源使用率（CPU/Memory）。" +
			"如果發現資源接近瓶頸，請給出具體的擴容或優化建議。",
	})
	if err != nil {
		log.Fatalf("無法建立 Agent: %v", err)
	}

	// 3. 建立 Session Service 與 Runner 🏃
	sessionService := session.InMemoryService()
	r, err := runner.New(runner.Config{
		AppName:        "SRE_App",
		Agent:          myAgent,
		SessionService: sessionService,
	})
	if err != nil {
		log.Fatalf("無法建立 Runner: %v", err)
	}

	// 4. 建立對話 Session
	const userID = "user1"
	sessResp, err := sessionService.Create(ctx, &session.CreateRequest{
		AppName: "SRE_App",
		UserID:  userID,
	})
	if err != nil {
		log.Fatalf("無法建立 Session: %v", err)
	}
	sessionID := sessResp.Session.ID()

	fmt.Println("🚀 SRE 助手已上線！請輸入您的問題（輸入 'exit' 退出）：")

	// 5. 建立對話循環 🔄
	// 使用 scanner 讀取標準輸入 (stdin)
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("\n👤 您: ")
		if !scanner.Scan() {
			break
		}
		input := scanner.Text()

		// 檢查是否要退出
		if strings.ToLower(input) == "exit" {
			fmt.Println("👋 再見！")
			break
		}

		// 6. 讓 Agent 產生回應 💬
		// 使用 runner.Run 將問題傳給 Agent，並迭代事件取得最終回應
		msg := &genai.Content{
			Role:  "user",
			Parts: []*genai.Part{{Text: input}},
		}

		var responseText string
		for event, err := range r.Run(ctx, userID, sessionID, msg, agent.RunConfig{}) {
			if err != nil {
				fmt.Printf("❌ 發生錯誤: %v\n", err)
				break
			}
			// 收集最終（非串流片段）的文字回應
			if event != nil && !event.Partial && event.Content != nil {
				for _, part := range event.Content.Parts {
					if part.Text != "" {
						responseText = part.Text
					}
				}
			}
		}

		if responseText != "" {
			fmt.Printf("🤖 助手: %s\n", responseText)
		}
	}
}
