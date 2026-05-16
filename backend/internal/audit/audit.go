// Package audit centraliza o registro de auditoria compartilhado entre módulos.
// O shape do documento é genérico: targetUid carrega o id da entidade alvo
// (uid de usuário, eventoId, produtoId, etc.) e entityType discrimina o tipo ("user"|"evento"|"produto").
package audit

import "time"

// Collection é o nome da coleção Firestore de auditoria.
const Collection = "audit"

// Data monta o mapa gravado na coleção de auditoria.
// targetID é o id da entidade alvo (genérico); entityType discrimina o tipo.
// Os campos actorUid/targetUid/action/timestamp são byte-a-byte idênticos ao
// helper auditData histórico do admin — entityType é o único acréscimo.
func Data(actorUID, entityType, targetID, action string) map[string]interface{} {
	return map[string]interface{}{
		"actorUid":   actorUID,
		"entityType": entityType,
		"targetUid":  targetID,
		"action":     action,
		"timestamp":  time.Now().UTC(),
	}
}
