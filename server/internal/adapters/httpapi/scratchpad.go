package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	scratchapp "github.com/bensuskins/family-hub/internal/application/scratchpad"
	scratchdomain "github.com/bensuskins/family-hub/internal/domain/scratchpad"
)

const maxScratchpadBytes = 1 << 20

type ScratchpadHandler struct{ service *scratchapp.Service }

func NewScratchpadHandler(service *scratchapp.Service) *ScratchpadHandler {
	return &ScratchpadHandler{service: service}
}

func (handler *ScratchpadHandler) Get(writer http.ResponseWriter, request *http.Request) {
	scratchpad, err := handler.service.Get(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not load scratchpad", err)
		return
	}
	writeJSON(writer, http.StatusOK, scratchpadResponseFor(scratchpad))
}

func (handler *ScratchpadHandler) Save(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Strokes []scratchpadStrokeBody `json:"strokes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxScratchpadBytes)).Decode(&body); err != nil {
		writeJSONError(writer, http.StatusBadRequest, "scratchpad drawing is invalid or too large")
		return
	}
	user := middleware.GetUser(request.Context())
	scratchpad, err := handler.service.Save(request.Context(), scratchpadDomainStrokes(body.Strokes), user.ID)
	if err != nil {
		if errors.Is(err, scratchdomain.ErrTooManyStrokes) || errors.Is(err, scratchdomain.ErrInvalidStroke) || errors.Is(err, scratchdomain.ErrInvalidPoint) {
			writeJSONError(writer, http.StatusBadRequest, err.Error())
			return
		}
		writeAPIError(writer, request, http.StatusInternalServerError, "could not save scratchpad", err)
		return
	}
	writeJSON(writer, http.StatusOK, scratchpadResponseFor(scratchpad))
}

type scratchpadPointBody struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type scratchpadStrokeBody struct {
	Color  string                `json:"color"`
	Points []scratchpadPointBody `json:"points"`
}
type scratchpadResponse struct {
	Strokes   []scratchpadStrokeBody `json:"strokes"`
	UpdatedAt time.Time              `json:"updatedAt"`
}

func scratchpadDomainStrokes(values []scratchpadStrokeBody) []scratchdomain.Stroke {
	if values == nil {
		return nil
	}
	strokes := make([]scratchdomain.Stroke, len(values))
	for i, value := range values {
		strokes[i].Color = value.Color
		if value.Points != nil {
			strokes[i].Points = make([]scratchdomain.Point, len(value.Points))
			for j, point := range value.Points {
				strokes[i].Points[j] = scratchdomain.Point{X: point.X, Y: point.Y}
			}
		}
	}
	return strokes
}

func scratchpadResponseFor(snapshot scratchdomain.Snapshot) scratchpadResponse {
	var strokes []scratchpadStrokeBody
	if snapshot.Strokes != nil {
		strokes = make([]scratchpadStrokeBody, len(snapshot.Strokes))
		for i, stroke := range snapshot.Strokes {
			strokes[i].Color = stroke.Color
			if stroke.Points != nil {
				strokes[i].Points = make([]scratchpadPointBody, len(stroke.Points))
				for j, point := range stroke.Points {
					strokes[i].Points[j] = scratchpadPointBody{X: point.X, Y: point.Y}
				}
			}
		}
	}
	return scratchpadResponse{Strokes: strokes, UpdatedAt: snapshot.UpdatedAt}
}
