package vehicle

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
)

type Handler struct {
	svc    *Service
	userID func(*gin.Context) uuid.UUID
}

func NewHandler(svc *Service, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{svc: svc, userID: userID}
}

// RegisterPublic mounts the catalog under /vehicles/catalog.
func (h *Handler) RegisterPublic(rg *gin.RouterGroup) {
	g := rg.Group("/vehicles/catalog")
	g.GET("/brands", h.brands)
	g.GET("/brands/:id/models", h.models)
	g.GET("/models/:id/variants", h.variants)
	g.GET("/variants/:id", h.variant)
}

// RegisterMe mounts /me/vehicles and /me/vehicle-requests on an authenticated group.
func (h *Handler) RegisterMe(rg *gin.RouterGroup) {
	g := rg.Group("/me/vehicles")
	g.GET("", h.listMine)
	g.POST("", h.add)
	g.GET("/:id", h.getMine)
	g.PATCH("/:id", h.update)
	g.POST("/:id/default", h.setDefault)
	g.DELETE("/:id", h.delete)

	rg.GET("/me/vehicle-requests", h.listRequests)
	rg.POST("/me/vehicle-requests", h.createRequest)
}

func cacheable(c *gin.Context) { c.Header("Cache-Control", "public, max-age=300") }

func (h *Handler) brands(c *gin.Context) {
	out, err := h.svc.ListBrands(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cacheable(c)
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) models(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Brand")
	if !ok {
		return
	}
	out, err := h.svc.ListModels(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cacheable(c)
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) variants(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Model")
	if !ok {
		return
	}
	out, err := h.svc.ListVariants(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cacheable(c)
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) variant(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Vehicle variant")
	if !ok {
		return
	}
	out, err := h.svc.GetVariant(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cacheable(c)
	c.JSON(http.StatusOK, out)
}

func (h *Handler) listMine(c *gin.Context) {
	out, err := h.svc.ListMine(c.Request.Context(), h.userID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) getMine(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Vehicle")
	if !ok {
		return
	}
	out, err := h.svc.GetMine(c.Request.Context(), h.userID(c), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) add(c *gin.Context) {
	var in AddInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	out, err := h.svc.Add(c.Request.Context(), h.userID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (h *Handler) update(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Vehicle")
	if !ok {
		return
	}
	var in UpdateInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	out, err := h.svc.Update(c.Request.Context(), h.userID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) setDefault(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Vehicle")
	if !ok {
		return
	}
	out, err := h.svc.SetDefault(c.Request.Context(), h.userID(c), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) delete(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Vehicle")
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), h.userID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listRequests(c *gin.Context) {
	out, err := h.svc.ListRequests(c.Request.Context(), h.userID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) createRequest(c *gin.Context) {
	var in RequestInput
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	out, err := h.svc.CreateRequest(c.Request.Context(), h.userID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}
