import SwaggerParser from '@apidevtools/swagger-parser';

await SwaggerParser.validate('../docs/openapi.yaml');
console.log('OpenAPI 3.0.3: valid (phase 1: 16 implemented operations)');
