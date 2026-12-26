package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/runtime"
	"yy/internal/tools"
)

// browserScreenshotTool is the browser_screenshot tool: a picture of the page
// in the right-panel browser, for the model to look at.
func browserScreenshotTool(a *app) tool.Tool {
	return tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
		Name:        "browser_screenshot",
		Description: "Take a PNG screenshot of the right-panel browser page as an image.",
	}, func(ctx context.Context, in tools.BrowserScreenshotInput) (string, error) {
		return a.browserScreenshot(ctx, in)
	}))
}

// browserScreenshot captures the right-panel browser page and leaves the PNG
// in the shot store under this call's ID. The provider middleware attaches it
// to the next model call as an image, so the model sees what the page looks
// like as well as what its text says.
func (a *app) browserScreenshot(ctx context.Context, _ tools.BrowserScreenshotInput) (string, error) {
	v, err := a.newBrowserView()
	if err != nil {
		return toolText("", err)
	}
	page := mygoPage{v.Page()}
	if runtime.IsBlankPage(page) {
		return "No page is open in the right-panel browser; call browser_open first.", nil
	}
	data, err := v.CapturePage()
	if err != nil {
		return toolText("", fmt.Errorf("could not take a screenshot: %w", err))
	}
	if len(data) == 0 {
		return toolText("", errors.New("the browser returned an empty screenshot"))
	}
	w, h := imageSize(data)
	data, w, h = shrinkShot(data, w, h)
	summary := runtime.PageSummary(ctx, page)
	sh := &shot{
		Data:      data,
		MediaType: "image/png",
		Name:      "browser.png",
		W:         w,
		H:         h,
		Note:      "Screenshot of the right-panel browser page" + summary,
	}
	attached := false
	if a.shots != nil {
		if id := shotCallID(ctx); id != "" {
			a.shots.put(id, sh)
			attached = true
		}
	}
	// The chat shows the screenshot too, so the person sees what the model saw.
	a.reportShot(ctx, sh)
	out := fmt.Sprintf("Took a screenshot of the browser page (%dx%d px, PNG)", w, h) + summary
	if attached {
		return out + "\nThe screenshot is attached to this step as an image.", nil
	}
	return out + "\nThe screenshot could not be attached to this step.", nil
}
