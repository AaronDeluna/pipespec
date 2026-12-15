package runner

import (
	"fmt"
	"strings"
)

// stepInput is everything the runner tells an agent about its step.
type stepInput struct {
	TaskID      string
	Agent       string
	Step, Total int
	Description string // task.md
	Input       string // handoff of the previous step
	InputFrom   string // which stage the input came from
	Feedback    string // why the step is redone
	TaskDir     string
	StageDir    string
	HandoffPath string
	AskTargets  []string // earlier steps the agent may ask through the bus
}

// maxInline limits how much of a file goes into the prompt.
const maxInline = 32 * 1024

func stepPrompt(in stepInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Ты — агент «%s», этап %d из %d в пайплайне PipeSpec. Задача %s.\n\n", in.Agent, in.Step, in.Total, in.TaskID)

	b.WriteString("## Задача\n\n")
	b.WriteString(clip(in.Description))
	b.WriteString("\n\n")

	if in.Input != "" {
		fmt.Fprintf(&b, "## Итог предыдущего этапа (%s)\n\n%s\n\n", in.InputFrom, clip(in.Input))
	} else if in.Step == 1 {
		b.WriteString("Это первый этап: входа от других агентов нет.\n\n")
	}

	if in.Feedback != "" {
		fmt.Fprintf(&b, "## Это повторный заход: прошлый результат не принят\n\n%s\n\n", clip(in.Feedback))
	}

	b.WriteString("## Правила\n\n")
	fmt.Fprintf(&b, "- Папка задачи: %s. Её можно читать, но менять там можно только папку своего этапа.\n", in.TaskDir)
	fmt.Fprintf(&b, "- Папка твоего этапа: %s. Рабочие артефакты клади туда.\n", in.StageDir)
	if len(in.AskTargets) > 0 {
		fmt.Fprintf(&b, "- Если без уточнения нельзя продолжить, задай вопрос тулом ask сервера pipespec. Спросить можно: %s.\n",
			strings.Join(in.AskTargets, ", "))
	}
	fmt.Fprintf(&b, "- В конце обязательно запиши %s: что сделано, что важно знать следующему этапу, что осталось открытым. Без этого файла этап не засчитывается.\n", in.HandoffPath)
	return b.String()
}

func answerPrompt(agent, taskID, question, asker, handoff, description string) string {
	return fmt.Sprintf(`Ты — агент «%s» в пайплайне PipeSpec, задача %s. Свой этап ты уже завершил.
Агент «%s» задаёт тебе вопрос. Ответь коротко и по существу, опираясь на свой итог ниже.
Не противоречь своему итогу. Если ответа в нём нет, так и скажи. Ничего не меняй в файлах.

## Задача

%s

## Твой итог (handoff.md)

%s

## Вопрос

%s
`, agent, taskID, asker, clip(description), clip(handoff), question)
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxInline {
		return s
	}
	return s[:maxInline] + "\n\n[…обрезано, полный текст — в файле]"
}
