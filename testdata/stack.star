# A vertical gap does not contribute to either horizontal width.
def intrinsic(r):
    label, description = r.items
    a = r.intrinsic(label)
    b = r.intrinsic(description)
    return compose.widths(max(a.min_content, b.min_content),
                          max(a.max_content, b.max_content))
