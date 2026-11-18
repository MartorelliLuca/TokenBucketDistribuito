package manager

/*TEST DA METTERE:
* TestNewManager					Il Manager viene creato correttamente e la mappa è inizializzata e vuota.
* TestCreateBucket					Riesci a creare un bucket per un client valido.
* TestCreateBucketDuplicate			Non puoi creare due bucket con lo stesso clientID.
* TestCreateBucketEmptyClientID		Un ID vuoto viene rifiutato.
* TestCreateBucketInvalidParameters	Parametri non validi (capacità o refill rate) vengono rifiutati.
* TestGetBucket						Riesci a recuperare il bucket del client corretto.
* TestGetBucketNotFound				Se il client non esiste, ricevi un errore.
 */
