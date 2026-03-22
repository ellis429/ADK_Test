package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	openai "github.com/byebyebruce/adk-go-openai"
	"github.com/joho/godotenv"
	go_openai "github.com/sashabaranov/go-openai"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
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

	// 1. 根據環境變數 MODEL_PROVIDER 選擇模型 🧠
	// 支援 "gemini"（預設）或 "openai" 模式
	provider := strings.ToLower(os.Getenv("MODEL_PROVIDER"))
	if provider == "" {
		provider = "gemini"
	}

	var llmModel model.LLM
	var err error

	switch provider {
	case "openai":
		// ── OpenAI 模式 ──────────────────────────────────────────
		modelName := os.Getenv("OPENAI_MODEL")
		if modelName == "" {
			modelName = "gpt-4o"
		}
		apiKey := os.Getenv("OPENAI_API_KEY")
		if apiKey == "" {
			log.Fatal("❌ 請在 .env 設定 OPENAI_API_KEY")
		}
		openaiCfg := go_openai.DefaultConfig(apiKey)
		if baseURL := os.Getenv("OPENAI_BASE_URL"); baseURL != "" {
			openaiCfg.BaseURL = baseURL
		}
		llmModel = openai.NewOpenAIModel(modelName, openaiCfg)
		fmt.Printf("🤖 使用 OpenAI 模式，模型：%s\n", modelName)

	default:
		// ── Gemini 模式（預設）───────────────────────────────────
		modelName := os.Getenv("GEMINI_MODEL")
		if modelName == "" {
			modelName = "gemini-2.0-flash"
		}
		apiKey := os.Getenv("GOOGLE_API_KEY")
		fmt.Printf("🔑 Google API Key: %s\n", apiKey)
		llmModel, err = gemini.NewModel(ctx, modelName, &genai.ClientConfig{
			APIKey: apiKey,
		})
		if err != nil {
			log.Fatalf("無法建立 Gemini 模型: %v", err)
		}
		fmt.Printf("🤖 使用 Gemini 模式，模型：%s\n", modelName)
	}

	// 2. 定義 SRE 助手 Agent 🤖
	myAgent, err := llmagent.New(llmagent.Config{
		Name:  "SRE_Helper",
		Model: llmModel,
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
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("\n👤 您: ")
		if !scanner.Scan() {
			break
		}
		input := scanner.Text()

		if strings.ToLower(input) == "exit" {
			fmt.Println("👋 再見！")
			break
		}

		// 6. 讓 Agent 產生回應 💬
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
