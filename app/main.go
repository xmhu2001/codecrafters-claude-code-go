package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/adrg/frontmatter"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

type Skill struct {
	Name string `yaml:"name"`
	Description string `yaml:"description"`
}

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	if prompt == "" {
		panic("Prompt must not be empty")
	}

	prompt, _ = parseArgumetns(prompt)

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

	var messages []openai.ChatCompletionMessageParamUnion

	var systemPrompt strings.Builder
	systemPrompt.WriteString("You have access to the following skills:\n")
	
	entries, err := os.ReadDir(".claude/skills")
	if err != nil && !os.IsNotExist(err) {
    	panic(err)
	}

	for _, entry := range entries {
		path := filepath.Join(".claude", "skills", entry.Name(), "SKILL.md")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		
		var skill Skill
		_, err = frontmatter.Parse(bytes.NewReader(data), &skill)
		if err != nil || skill.Name == "" || skill.Description == "" {
			continue
		}
		fmt.Fprintf(&systemPrompt, "- %s: %s\n",
	        skill.Name, skill.Description,
	    )
	}
	
	messages = append(messages,
    	openai.SystemMessage(systemPrompt.String()),
     	openai.UserMessage(prompt),
	)
	
	for {
		client := openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseUrl))
		
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model: model,
				Messages: messages,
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
					{
						OfFunction: &openai.ChatCompletionFunctionToolParam{
							Function: shared.FunctionDefinitionParam{
								Name:"write_file",
								Description: openai.String("Write content to a file"),
								Parameters: shared.FunctionParameters{
									"type":"object",
									"tool_call_id": "1747",
									"properties": map[string]any{
										"file_path": map[string]any{
											"type": "string",
											"description": "The path of the file to write to",
										},
										"content": map[string]any{
											"type": "string",
											"description": "The content to write to the file",
										},
									},
									"required": []string{"file_path", "content"},
								},
							},
						},
					},
					{
						OfFunction: &openai.ChatCompletionFunctionToolParam{
							Function: shared.FunctionDefinitionParam{
								Name:"bash",
								Description: openai.String("Execute a shell command"),
								Parameters: shared.FunctionParameters{
									"type":"object",
									"tool_call_id": "1748",
									"properties": map[string]any{
										"command": map[string]any{
											"type": "string",
											"description": "The command to execute",
										},
									},
									"required": []string{"command"},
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
		
		if resp.Choices[0].FinishReason == "stop" {
			fmt.Print(resp.Choices[0].Message.Content)
			break
		}
		
		if resp.Choices[0].FinishReason == "tool_calls" {
			msg := resp.Choices[0].Message
			messages = append(messages, msg.ToParam())

			for _, toolcall := range msg.ToolCalls {
				tool_name := toolcall.Function.Name
				tool_args := toolcall.Function.Arguments
				var result string
				if tool_name == "read_file" {
					var args struct {
						FilePath string `json:"file_path"`
					}
					
					err := json.Unmarshal([]byte(tool_args),&args)
					if err != nil {
						panic(err)
					}
					result, _ = readFile(args.FilePath)
					messages = append(messages, openai.ToolMessage(result, toolcall.ID))
				} else if tool_name == "write_file" {
					var args struct {
						FilePath string `json:"file_path"`
						Content string `json:"content"`
					}

					err := json.Unmarshal([]byte(tool_args),&args)
					if err != nil {
						panic(err)
					}

					err = os.WriteFile(args.FilePath, []byte(args.Content), 0o644)
					if err != nil {
						result = err.Error()
					} else {
						result = "File written successfully"
					}

					messages = append(messages, openai.ToolMessage(result, toolcall.ID))
				} else if tool_name == "bash" {
					var args struct {
						Command string `json:"command"`
					}

					err := json.Unmarshal([]byte(tool_args),&args)
					if err != nil {
						panic(err)
					}
					
					cmd := exec.Command("bash", "-c", args.Command)

					output, err := cmd.CombinedOutput()
					
					if err != nil {
						 result = fmt.Sprintf("%s\n%s", err.Error(), string(output))
					} else {
						result = string(output)
					}
					messages = append(messages, openai.ToolMessage(result, toolcall.ID))
				}
			}
		} else {
			messages = append(messages, resp.Choices[0].Message.ToParam())
		}
	}
}

func parseArgumetns(prompt string) (string, error) {
	if string(prompt[0]) == "/" {
		path := filepath.Join(".claude", "skills", string(prompt[1:]), "SKILL.md")
		data, err := os.ReadFile(path)
		if err != nil {
			return err.Error(), err
		}
		
		var skill Skill
		body, err := frontmatter.Parse(bytes.NewReader(data), &skill)
		return string(body), nil
	}
	return prompt, nil
}

func readFile(filepath string) (string, error) {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
