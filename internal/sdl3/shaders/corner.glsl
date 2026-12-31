// Count the covered samples in each row of a 16x16 grid. Only pixels
// that straddle a curved edge need the circle intersections.
float cornerCoverage(vec2 p, float radius, vec4 bounds) {
    // Skip the straight spans before rounding the box. Allow half a pixel
    // for snapping and half a pixel for the sample footprint.
    vec2 inset = min(p - bounds.xy, bounds.zw - p);
    if (max(inset.x, inset.y) >= radius + 1.0) return 1.0;

    // Match the straight edges' half-open pixel-center rule. Otherwise a
    // fractional origin can leave a half-covered pixel at the tangent.
    vec4 box = ceil(bounds - 0.5);
    vec2 size = box.zw - box.xy;
    radius = min(radius, 0.5 * min(size.x, size.y));
    vec2 lo = box.xy + radius - p;
    vec2 hi = box.zw - radius - p;
    vec2 d = max(lo, -hi);
    float r2 = radius * radius;
    vec2 farthest = d + 0.5;
    if (dot(farthest, farthest) <= r2) return 1.0;
    vec2 nearest = max(d - 0.5, vec2(0.0));
    if (dot(nearest, nearest) >= r2) return 0.0;

    float count = 0.0;
    for (int row = 0; row < 16; ++row) {
        float y = (float(row) - 7.5) / 16.0;
        float dy = max(max(lo.y - y, y - hi.y), 0.0);
        if (dy > radius) continue;
        float reach = sqrt(max(0.0, r2 - dy * dy));
        float first = ceil((lo.x - reach) * 16.0 + 7.5);
        float last = floor((hi.x + reach) * 16.0 + 7.5);
        count += max(0.0, min(15.0, last) - max(0.0, first) + 1.0);
    }
    return count / 256.0;
}
