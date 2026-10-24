import { fileURLToPath } from 'node:url';
import SwaggerParser from '@apidevtools/swagger-parser';

await SwaggerParser.validate(fileURLToPath(new URL('../../docs/openapi.yaml', import.meta.url)));
console.log('OpenAPI 3.0.3: valid (municipal management extension)');
