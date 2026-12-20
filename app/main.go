package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

type message struct {
	Role string `json:"role"`
	Content string `json:"content"`
	ToolCallID string `json:"tool_call_id"`
	ToolCalls []toolcalls `json:"tool_calls"`
}

type toolcalls struct {
	ID string `json:"id"`
	Type string `json:"type"`
	FuncSpec funcSpec `json:"function"`
}

type funcSpec struct {
	Name string `json:"name"`
	Arguments string `json:"arguments"`
}

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	if prompt == "" {
		panic("Prompt must not be empty")
	}

	// CodeCrafters sets OPENROUTER_API_KEY and OPENROUTER_BASE_URL when it runs your tests.
	// To run your program locally, set OPENROUTER_API_KEY to your own OpenRouter key.
	apiKey := os.Getenv("OPENROUTER_API_KEY")
	baseUrl := os.Getenv("OPENROUTER_BASE_URL")
	if baseUrl == "" {
		baseUrl = "https://openrouter.ai/api/v1"
	}

	// CodeCrafters sets OPENROUTER_MODEL to anthropic/claude-haiku-4.5 when it runs your tests. Locally, you can set it to any model.
	model := os.Getenv("OPENROUTER_MODEL")
	if model == "" {
		model = "anthropic/claude-haiku-4.5"
	}

	if apiKey == "" {
		panic("OPENROUTER_API_KEY is not set. CodeCrafters sets it when you run `codecrafters test` or `codecrafters submit`. To run your program directly, set it to your own OpenRouter key.")
	}

	var messages []message

	messages = append(messages, message{
		Role: "user",
		Content: prompt,
	})

	var chatCompletionMessageParamUniom []openai.ChatCompletionMessageParamUnion

	chatCompletionMessageParamUniom = append(chatCompletionMessageParamUniom, openai.ChatCompletionMessageParamUnion{
		OfUser: &openai.ChatCompletionUserMessageParam{
			Content: openai.ChatCompletionUserMessageParamContentUnion{
				OfString: openai.String(prompt),
			},
		},
	})
	
	for {
		client := openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseUrl))
		
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model: model,
				Messages: chatCompletionMessageParamUniom,
				Tools: []openai.ChatCompletionToolUnionParam{
					{
						OfFunction: &openai.ChatCompletionFunctionToolParam{
							Function: shared.FunctionDefinitionParam{
								Name:"read_file",
								Description: openai.String("Read and return the contents of a file"),
								Parameters: shared.FunctionParameters{
									"type":"object",
									"tool_call_id": "1746",
									"properties": map[string]any{
										"file_path": map[string]any{
											"type": "string",
											"description": "The path to the file to read",
										},
									},
									"required": []string{"file_path"},
								},
							},
						},
					},
				},
			},
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if len(resp.Choices) == 0 {
			panic("No choices in response")
		}
	
		// You can use print statements as follows for debugging, they'll be visible when running tests.
		fmt.Fprintln(os.Stderr, "Logs from your program will appear here!")
		
		if resp.Choices[0].FinishReason == "stop" {
			fmt.Print(resp.Choices[0].Message.Content)
			break
		}
		
		if resp.Choices[0].FinishReason == "tool_calls" {
			messages = append(messages, message{
				Role: "assistant",
				ToolCalls: []toolcalls{
					{
						ID: "1746",
						Type: "function",
						FuncSpec: funcSpec{
							Name: resp.Choices[0].Message.ToolCalls[0].Function.Name,
							Arguments: resp.Choices[0].Message.ToolCalls[0].Function.Arguments,
						},
					},
				},
			})
			chatCompletionMessageParamUniom = append(chatCompletionMessageParamUniom, openai.ChatCompletionMessageParamUnion{
				OfAssistant: &openai.ChatCompletionAssistantMessageParam{
					ToolCalls: []openai.ChatCompletionMessageToolCallUnionParam{
						{
							OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
								ID: "1746",
								Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
									Name: resp.Choices[0].Message.ToolCalls[0].Function.Name,
									Arguments: resp.Choices[0].Message.ToolCalls[0].Function.Arguments,
								},
							},
						},
					},
				},
			})
			tool_name := resp.Choices[0].Message.ToolCalls[0].Function.Name
			tool_args := resp.Choices[0].Message.ToolCalls[0].Function.Arguments
			if tool_name == "read_file" {
				var args struct {
					FilePath string `json:"file_path"`
				}
				
				err := json.Unmarshal([]byte(tool_args),&args)
				if err != nil {
					panic(err)
				}
				data, _ := readFile(args.FilePath)
				messages = append(messages, message{
					Role: "tool",
					Content: data,
					ToolCallID: "1746",
				})
				chatCompletionMessageParamUniom = append(chatCompletionMessageParamUniom, openai.ChatCompletionMessageParamUnion{
					OfTool: &openai.ChatCompletionToolMessageParam{
						ToolCallID: "1746",
						Content: openai.ChatCompletionToolMessageParamContentUnion{
							OfString: openai.String(data),
						},
					},
				})
			}
		} else {
			messages = append(messages, message{
				Role: "assistant",
				Content: resp.Choices[0].Message.Content,
			})
			chatCompletionMessageParamUniom = append(chatCompletionMessageParamUniom, openai.ChatCompletionMessageParamUnion{
				OfAssistant: &openai.ChatCompletionAssistantMessageParam{
					Content: openai.ChatCompletionAssistantMessageParamContentUnion{
						OfString: openai.String(resp.Choices[0].Message.Content),
					},
				},
			})
		}
	}
}

func readFile(filepath string) (string, error) {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
